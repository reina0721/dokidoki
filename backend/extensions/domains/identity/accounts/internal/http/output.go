package http

type Reply struct {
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

func Result(ok bool, msg string) Reply { return Reply{Success: ok, Message: msg} }
