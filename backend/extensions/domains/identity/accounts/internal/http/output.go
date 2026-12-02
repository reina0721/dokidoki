package http

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type Reply struct {
	result       transport.Result
	Success      bool    `json:"success"`
	Message      string  `json:"message"`
	UUID         string  `json:"UUID,omitempty"`
	UID          *int64  `json:"uid,omitempty"`
	Token        string  `json:"token,omitempty"`
	Email        string  `json:"email,omitempty"`
	Hint         string  `json:"userDataBootstrapHint,omitempty"`
	PasswordHint *string `json:"passwordHint,omitempty"`
	Factor       string  `json:"authenticatorType,omitempty"`
	Exists       *bool   `json:"exists,omitempty"`
	TokenOK      *bool   `json:"userTokenOk,omitempty"`
}

// Rejected and Unavailable retain the established wire envelope. The use case
// selects a category only when it knows what the failing operation means.
func (r Reply) Rejected() Reply    { r.result = transport.BusinessFailure; return r }
func (r Reply) Unavailable() Reply { r.result = transport.DependencyFailure; return r }

// ProofFailureText is the safe account wire projection for any verification provider.
const ProofFailureText = "验证码错误、已过期或已达到尝试上限"

func (r Reply) Failed(err error) Reply {
	r.result = transport.Failure(err)
	return r
}

func (r Reply) ProofFailed(err error) Reply {
	r.Message += ProofFailureText
	return r.Failed(err)
}

func writeReply(ctx context.Context, codec JSON, w http.ResponseWriter, reply Reply) {
	if reply.Success {
		transport.ReportResult(ctx, transport.Succeeded)
	} else if reply.result != transport.Unclassified {
		transport.ReportResult(ctx, reply.result)
	}
	codec.Write(w, reply)
}

func Result(ok bool, msg string) Reply { return Reply{Success: ok, Message: msg} }

// AuditOutcome projects the account use case's own decision, including 200 failures.
func (r Reply) AuditOutcome() audit.Outcome {
	if r.Success {
		return audit.Succeeded
	}
	if r.result == transport.BusinessFailure {
		return audit.Denied
	}
	return audit.Failed
}
