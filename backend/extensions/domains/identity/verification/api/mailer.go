package api

import "github.com/reina0721/dokidoki/backend/contracts/infra/mail"

// Email is the completed subject and HTML returned by the verification template capability.
type Email struct{ Subject, HTML string }

// Mailer accepts one fully rendered submission after its reservation commit.
type Mailer = mail.Deliverer
