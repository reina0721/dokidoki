// Package access defines the two independently owned proofs needed by a
// guarded operation. An absent numeric identity differs from identity zero.
package access

import "context"

type Subject = struct {
	UUID string
	UID  *int64
}

type SessionProof func(context.Context, Subject, string) (bool, error)
type PathProof func(context.Context, Subject, string) (bool, error)

func (p SessionProof) ValidSession(ctx context.Context, subject Subject, token string) (bool, error) {
	return p(ctx, subject, token)
}

func (p PathProof) AllowedPath(ctx context.Context, subject Subject, path string) (bool, error) {
	return p(ctx, subject, path)
}
