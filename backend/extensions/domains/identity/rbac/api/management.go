package api

import (
	"encoding/json"
	"errors"
)

type RBACPath struct {
	ID             json.RawMessage
	Version        *int
	UUID           string
	Path           string
	Type           *string
	Color          *string
	Description    *string
	Creator        string
	Editor         string
	Created        int64
	Edited         int64
	IsAssignedOnce *bool
}

type RBACRole struct {
	ID          json.RawMessage
	Version     *int
	UUID        string
	Name        string
	Type        *string
	Color       *string
	Description *string
	Permissions []string
	Creator     string
	Editor      string
	Created     int64
	Edited      int64
	Paths       *[]RBACPath
}

type RBACUserRoles struct {
	ID       json.RawMessage
	UID      int64
	UUID     string
	Username *string
	Nickname *string
	Avatar   *string
	Roles    []RBACRole
}

// Search describes the filters and paging passed to the two RBAC collection queries.
type RBACSearch struct {
	Page, PageSize int64
	Path           struct {
		Path                     string
		Type, Color, Description *string
	}
	Role struct {
		Name                     string
		Type, Color, Description *string
	}
}

var (
	ErrRBACAssigned  = errors.New("RBAC path is assigned")
	ErrRBACReference = errors.New("RBAC reference does not exist")
	ErrAbsent        = errors.New("RBAC subject or role is absent")
)

// Deletion records the acknowledgement available from a storage operation.
type Deletion uint8

const (
	DeletionUnconfirmed Deletion = iota
	DeletionUnchanged
	DeletionMatched
)

func DeleteResult(matched bool, err error) (Deletion, error) {
	if err != nil {
		return DeletionUnconfirmed, err
	}
	if matched {
		return DeletionMatched, nil
	}
	return DeletionUnchanged, nil
}
