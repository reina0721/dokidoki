package api

import "errors"

var ErrCommentSender = errors.New("comment sender profile unavailable")

var ErrCommentOwner = errors.New("comment belongs to another user")
var ErrCommentNotFound = errors.New("comment not found")
