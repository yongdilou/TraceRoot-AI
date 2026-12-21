package project

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalid  = errors.New("invalid project input")
	ErrConflict = errors.New("project key already exists")
	ErrNotFound = errors.New("project not found")
)

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)

type Project struct {
	ID          string    `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateInput struct {
	Key              string
	Name             string
	Description      string
	CreatedBySubject string
}

func (in CreateInput) NormalizeAndValidate() (CreateInput, error) {
	in.Key = strings.TrimSpace(strings.ToLower(in.Key))
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.CreatedBySubject = strings.TrimSpace(in.CreatedBySubject)
	if !keyPattern.MatchString(in.Key) {
		return in, fmt.Errorf("%w: key must be 2-63 lowercase letters, digits, '_' or '-'", ErrInvalid)
	}
	if in.Name == "" || len(in.Name) > 160 {
		return in, fmt.Errorf("%w: name is required and must be at most 160 characters", ErrInvalid)
	}
	if len(in.Description) > 4000 || in.CreatedBySubject == "" ||
		len(in.CreatedBySubject) > 256 || strings.ContainsAny(in.CreatedBySubject, "\r\n\x00") {
		return in, fmt.Errorf("%w: description must be at most 4000 characters and creator subject is required", ErrInvalid)
	}
	return in, nil
}
