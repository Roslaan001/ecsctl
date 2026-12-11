// Package state manages ecsctl remote state stored in S3.
// Each context gets its own isolated state and lock file under a key prefix:
//
//	my-bucket/
//	├── prod/state.json
//	├── prod/state.lock
//	├── staging/state.json
//	└── staging/state.lock
//
// Locking uses S3 conditional PutObject writes.
package state

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/user"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

const (
	maxStateFileBytes = 50 * 1024 * 1024 // 50 MiB
	maxLockFileBytes  = 1 * 1024 * 1024  // 1 MiB
)

type lockDocument struct {
	LockID   string `json:"lockId"`
	LockedBy string `json:"lockedBy"`
	LockedAt string `json:"lockedAt"`
}
type ResourceType string

const (
	ResourceTypeCluster        ResourceType = "cluster"
	ResourceTypeService        ResourceType = "service"
	ResourceTypeExpressService ResourceType = "express-service"
	ResourceTypeGateway        ResourceType = "gateway"
)

// Resource is a single ECS resource tracked in state.
type Resource struct {
	Type          ResourceType      `json:"type"`
	Name          string            `json:"name"`
	ARN           string            `json:"arn"`
	Region        string            `json:"region"`
	Cluster       string            `json:"cluster,omitempty"` // services only
	CreatedBy     string            `json:"createdBy"`
	CreatedAt     time.Time         `json:"createdAt"`
	Tags          map[string]string `json:"tags,omitempty"`
	Configuration string            `json:"configuration,omitempty"`
}

// State is the top-level state document stored in S3.
type State struct {
	Version   string     `json:"version"`
	UpdatedAt time.Time  `json:"updatedAt"`
	Resources []Resource `json:"resources"`
}

// Backend reads and writes state to a specific key prefix inside an S3 bucket.
type Backend struct {
	s3          *s3.Client
	bucket      string
	stateKey    string // e.g. "prod/state.json"
	lockKey     string // e.g. "prod/state.lock"
	kmsKeyID    string // optional KMS key ID for state encryption
	lockID      string
	lockETag    string
	stateETag   string
	stateExists bool
}

// NewBackend creates a Backend for the given bucket and key prefix.
// keyPrefix should match the context name or a custom path, e.g. "prod", "team-a/eu-west-2".
// State lives at <keyPrefix>/state.json and lock at <keyPrefix>/state.lock.
func NewBackend(ctx context.Context, bucket, keyPrefix, region, profile, kmsKeyID string) (*Backend, error) {
	var opts []func(*config.LoadOptions) error
	if region != "" {
		opts = append(opts, config.WithRegion(region))
	}
	if profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}

	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}

	if keyPrefix == "" {
		keyPrefix = "default"
	}

	return &Backend{
		s3:       s3.NewFromConfig(cfg),
		bucket:   bucket,
		stateKey: keyPrefix + "/state.json",
		lockKey:  keyPrefix + "/state.lock",
		kmsKeyID: kmsKeyID,
	}, nil
}

// Load reads the current state from S3. Returns an empty State if none exists yet.
func (b *Backend) Load(ctx context.Context) (*State, error) {
	out, err := b.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(b.bucket),
		Key:    aws.String(b.stateKey),
	})
	if err != nil {
		var nsk *s3types.NoSuchKey
		if errors.As(err, &nsk) {
			b.stateETag = ""
			b.stateExists = false
			return &State{Version: "1", Resources: []Resource{}}, nil
		}
		return nil, fmt.Errorf("reading state from s3://%s/%s: %w", b.bucket, b.stateKey, err)
	}
	defer func() { _ = out.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(out.Body, maxStateFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading state body: %w", err)
	}
	if int64(len(data)) > maxStateFileBytes {
		return nil, fmt.Errorf("state object s3://%s/%s exceeds maximum allowed size of %d bytes", b.bucket, b.stateKey, maxStateFileBytes)
	}

	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parsing state JSON: %w", err)
	}
	b.stateETag = aws.ToString(out.ETag)
	b.stateExists = true
	return &st, nil
}

// Save writes the state to S3 under the configured key prefix.
func (b *Backend) Save(ctx context.Context, st *State) error {
	st.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling state: %w", err)
	}

	input := &s3.PutObjectInput{
		Bucket:      aws.String(b.bucket),
		Key:         aws.String(b.stateKey),
		Body:        bytes.NewReader(data),
		ContentType: aws.String("application/json"),
	}
	if b.stateExists {
		if b.stateETag == "" {
			return fmt.Errorf("cannot safely update state without its S3 ETag; reload state first")
		}
		input.IfMatch = aws.String(b.stateETag)
	} else {
		input.IfNoneMatch = aws.String("*")
	}
	if b.kmsKeyID != "" {
		input.ServerSideEncryption = s3types.ServerSideEncryptionAwsKms
		input.SSEKMSKeyId = aws.String(b.kmsKeyID)
	}

	out, err := b.s3.PutObject(ctx, input)
	if err != nil {
		return fmt.Errorf("writing state to s3://%s/%s: %w", b.bucket, b.stateKey, err)
	}
	b.stateETag = aws.ToString(out.ETag)
	b.stateExists = true
	return nil
}

// Lock acquires a distributed lock by writing a lock file conditional on its absence.
func (b *Backend) Lock(ctx context.Context) error {
	caller := currentUser()
	var tokenBytes [16]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return fmt.Errorf("creating lock token: %w", err)
	}
	lockID := hex.EncodeToString(tokenBytes[:])
	body, err := json.Marshal(lockDocument{
		LockID:   lockID,
		LockedBy: caller,
		LockedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("marshalling lock document: %w", err)
	}

	input := &s3.PutObjectInput{
		Bucket:      aws.String(b.bucket),
		Key:         aws.String(b.lockKey),
		Body:        bytes.NewReader(body),
		ContentType: aws.String("application/json"),
		IfNoneMatch: aws.String("*"),
	}
	if b.kmsKeyID != "" {
		input.ServerSideEncryption = s3types.ServerSideEncryptionAwsKms
		input.SSEKMSKeyId = aws.String(b.kmsKeyID)
	}

	out, err := b.s3.PutObject(ctx, input)
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && apiErr.ErrorCode() == "PreconditionFailed" {
			info, _ := b.lockInfo(ctx)
			return fmt.Errorf("state is locked by %s — wait or delete s3://%s/%s to force-unlock", info, b.bucket, b.lockKey)
		}
		return fmt.Errorf("acquiring lock: %w", err)
	}
	b.lockID = lockID
	b.lockETag = aws.ToString(out.ETag)
	return nil
}

// Unlock releases the lock by deleting the lock object.
func (b *Backend) Unlock(ctx context.Context) error {
	if b.lockID == "" || b.lockETag == "" {
		return fmt.Errorf("this backend does not hold the lock")
	}
	_, err := b.s3.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket:  aws.String(b.bucket),
		Key:     aws.String(b.lockKey),
		IfMatch: aws.String(b.lockETag),
	})
	if err == nil {
		b.lockID = ""
		b.lockETag = ""
	}
	return err
}

// LockInfo returns a human-readable description of the current lock.
func (b *Backend) LockInfo(ctx context.Context) (string, error) {
	return b.lockInfo(ctx)
}

// ForceUnlock removes a lock without checking its owner. Use only after
// confirming that no ecsctl operation is still using this state context.
func (b *Backend) ForceUnlock(ctx context.Context) error {
	_, err := b.s3.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(b.bucket),
		Key:    aws.String(b.lockKey),
	})
	return err
}

// ForceUnlockWithID removes a lock only if its lockId matches expectedLockID
// (or unconditionally when expectedLockID is empty).
func (b *Backend) ForceUnlockWithID(ctx context.Context, expectedLockID string) error {
	if expectedLockID != "" {
		doc, exists, err := b.readLockDocument(ctx)
		if err != nil {
			return fmt.Errorf("reading current lock for verification: %w", err)
		}
		if !exists {
			return nil
		}
		if doc.LockID != expectedLockID {
			return fmt.Errorf("lock ID mismatch: active lock has ID %q, expected %q", doc.LockID, expectedLockID)
		}
	}
	return b.ForceUnlock(ctx)
}

func (b *Backend) readLockDocument(ctx context.Context) (lockDocument, bool, error) {
	out, err := b.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(b.bucket),
		Key:    aws.String(b.lockKey),
	})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NoSuchKey" || apiErr.ErrorCode() == "NotFound") {
			return lockDocument{}, false, nil
		}
		return lockDocument{}, false, err
	}
	defer func() { _ = out.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(out.Body, maxLockFileBytes+1))
	if err != nil {
		return lockDocument{}, true, fmt.Errorf("reading lock body: %w", err)
	}
	if int64(len(data)) > maxLockFileBytes {
		return lockDocument{}, true, fmt.Errorf("lock object exceeds maximum allowed size of %d bytes", maxLockFileBytes)
	}
	var doc lockDocument
	_ = json.Unmarshal(data, &doc)
	return doc, true, nil
}

// lockInfo reads who holds the lock for a better error message.
func (b *Backend) lockInfo(ctx context.Context) (string, error) {
	doc, exists, err := b.readLockDocument(ctx)
	if err != nil {
		return "unknown", err
	}
	if !exists {
		return "not locked", nil
	}
	if doc.LockedBy == "" {
		return "unknown", nil
	}
	if doc.LockID != "" {
		return fmt.Sprintf("%s (since %s, lockId: %s)", doc.LockedBy, doc.LockedAt, doc.LockID), nil
	}
	return fmt.Sprintf("%s (since %s)", doc.LockedBy, doc.LockedAt), nil
}

// currentUser returns the OS username for lock metadata.
func currentUser() string {
	u, err := user.Current()
	if err != nil {
		return "unknown"
	}
	return u.Username
}

// --- State helper methods ---

// AddResource adds or replaces a resource by type, name, cluster, region, and ARN.
func (st *State) AddResource(r Resource) {
	for i, existing := range st.Resources {
		sameResource := existing.ARN != "" && r.ARN != "" && existing.ARN == r.ARN
		legacyMatch := existing.Region == r.Region && (existing.ARN == "" || r.ARN == "")
		if existing.Type == r.Type && existing.Name == r.Name && existing.Cluster == r.Cluster && (sameResource || legacyMatch) {
			if r.CreatedAt.IsZero() {
				r.CreatedAt = existing.CreatedAt
			}
			if r.CreatedBy == "" {
				r.CreatedBy = existing.CreatedBy
			}
			st.Resources[i] = r
			return
		}
	}
	st.Resources = append(st.Resources, r)
}

// RemoveResource removes a resource by type, name, and cluster.
func (st *State) RemoveResource(resourceType ResourceType, name, cluster string) {
	filtered := st.Resources[:0]
	for _, r := range st.Resources {
		if r.Type == resourceType && r.Name == name && r.Cluster == cluster {
			continue
		}
		filtered = append(filtered, r)
	}
	st.Resources = filtered
}

// RemoveResourceInRegion removes a resource by type, name, cluster, and region.
func (st *State) RemoveResourceInRegion(resourceType ResourceType, name, cluster, region string) {
	filtered := st.Resources[:0]
	for _, r := range st.Resources {
		if r.Type == resourceType && r.Name == name && r.Cluster == cluster && r.Region == region {
			continue
		}
		filtered = append(filtered, r)
	}
	st.Resources = filtered
}

// RemoveResourceByARN removes a resource by its globally unique ARN.
func (st *State) RemoveResourceByARN(arn string) {
	filtered := st.Resources[:0]
	for _, resource := range st.Resources {
		if resource.ARN == arn {
			continue
		}
		filtered = append(filtered, resource)
	}
	st.Resources = filtered
}

// RemoveClusterAndServices removes the cluster itself and any services deployed to it from the state.
func (st *State) RemoveClusterAndServices(clusterName string) {
	filtered := st.Resources[:0]
	for _, r := range st.Resources {
		if r.Type == ResourceTypeCluster && r.Name == clusterName {
			continue
		}
		if (r.Type == ResourceTypeService || r.Type == ResourceTypeExpressService) && r.Cluster == clusterName {
			continue
		}
		filtered = append(filtered, r)
	}
	st.Resources = filtered
}

// RemoveClusterAndServicesInRegion removes a cluster and its services only in
// the requested region, preserving same-named resources in other regions.
func (st *State) RemoveClusterAndServicesInRegion(clusterName, region string) {
	filtered := st.Resources[:0]
	for _, r := range st.Resources {
		if r.Region == region && ((r.Type == ResourceTypeCluster && r.Name == clusterName) || r.Cluster == clusterName) {
			continue
		}
		filtered = append(filtered, r)
	}
	st.Resources = filtered
}

// RemoveClusterAndServicesByARN removes a cluster and its services in the
// account and region identified by the cluster ARN.
func (st *State) RemoveClusterAndServicesByARN(clusterName, clusterARN, region string) {
	targetScope := arnScope(clusterARN)
	filtered := st.Resources[:0]
	for _, r := range st.Resources {
		belongsToCluster := (r.Type == ResourceTypeCluster && r.Name == clusterName) || r.Cluster == clusterName
		legacyInRegion := r.ARN == "" && region != "" && r.Region == region
		if belongsToCluster && (r.ARN == clusterARN || (targetScope != "" && arnScope(r.ARN) == targetScope) || legacyInRegion) {
			continue
		}
		filtered = append(filtered, r)
	}
	st.Resources = filtered
}

func arnScope(arn string) string {
	parts := strings.SplitN(arn, ":", 6)
	if len(parts) < 6 || parts[0] != "arn" {
		return ""
	}
	return strings.Join(parts[:5], ":")
}

// FindExpressServices returns tracked Express services, optionally filtered by cluster.
func (st *State) FindExpressServices(cluster string) []Resource {
	var result []Resource
	for _, resource := range st.Resources {
		if resource.Type == ResourceTypeExpressService && (cluster == "" || resource.Cluster == cluster) {
			result = append(result, resource)
		}
	}
	return result
}

// FindClusters returns all cluster resources in state.
func (st *State) FindClusters() []Resource {
	var result []Resource
	for _, r := range st.Resources {
		if r.Type == ResourceTypeCluster {
			result = append(result, r)
		}
	}
	return result
}

// FindServices returns all service resources, optionally filtered by cluster.
func (st *State) FindServices(cluster string) []Resource {
	var result []Resource
	for _, r := range st.Resources {
		if r.Type == ResourceTypeService {
			if cluster == "" || r.Cluster == cluster {
				result = append(result, r)
			}
		}
	}
	return result
}

// FindGateways returns all gateway resources in state.
func (st *State) FindGateways() []Resource {
	var result []Resource
	for _, r := range st.Resources {
		if r.Type == ResourceTypeGateway {
			result = append(result, r)
		}
	}
	return result
}
