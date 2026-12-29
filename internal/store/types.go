package store

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
)

// BitBool reads MySQL BIT(1) in both binary and numeric driver representations.
type BitBool bool

func (b *BitBool) Scan(src any) error {
	if raw, ok := src.([]byte); ok && len(raw) == 1 && (raw[0] == 0 || raw[0] == 1) {
		*b = raw[0] == 1
		return nil
	}
	v, err := driver.Bool.ConvertValue(src)
	if err != nil {
		return fmt.Errorf("scan BIT(1): %w", err)
	}
	*b = BitBool(v.(bool))
	return nil
}

func (b BitBool) Value() (driver.Value, error) { return bool(b), nil }

// nullable maps legacy NULLs to zero values for non-pointer domain fields.
type nullField[T any] struct{ dest *T }

func nullable[T any](dest *T) nullField[T] { return nullField[T]{dest} }
func (n nullField[T]) Scan(src any) error {
	var v sql.Null[T]
	if err := v.Scan(src); err != nil {
		return err
	}
	*n.dest = v.V
	return nil
}

type secretText struct {
	dest   **string
	cipher *crypto.Cipher
}

func (s secretText) Scan(src any) error {
	var raw sql.NullString
	if err := raw.Scan(src); err != nil {
		return err
	}
	*s.dest = nil
	if raw.Valid {
		plain, err := s.cipher.Decrypt(raw.String)
		// Java's EncryptedStringConverter accepts pre-encryption string columns.
		if err != nil {
			plain = raw.String
		}
		*s.dest = &plain
	}
	return nil
}

func (s secretText) Value() (driver.Value, error) {
	if *s.dest == nil {
		return nil, nil
	}
	return s.cipher.Encrypt(**s.dest)
}

type jsonColumn[T any] struct {
	dest   *T
	cipher *crypto.Cipher
}

func blob[T any](dest *T) jsonColumn[T] { return jsonColumn[T]{dest: dest} }

func (c jsonColumn[T]) Scan(src any) error {
	var raw sql.NullString
	if err := raw.Scan(src); err != nil {
		return err
	}
	var zero T
	*c.dest = zero
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return nil
	}
	// Git credentials are a single encrypted JSON document. Do not treat a
	// failed authentication tag as an empty credential.
	plain, err := c.cipher.Decrypt(raw.String)
	if err != nil {
		return err
	}
	if strings.TrimSpace(plain) == "null" {
		return nil
	}
	switch dest := any(c.dest).(type) {
	case **domain.PipelineBuildConfig:
		var snapshot struct {
			BuildVariables []*domain.BuildVariable `json:"buildVariables"`
		}
		if err := json.Unmarshal([]byte(plain), &snapshot); err != nil {
			return err
		}
		cfg := &domain.PipelineBuildConfig{BuildVariables: []domain.BuildVariable{}}
		for _, v := range snapshot.BuildVariables {
			if v != nil {
				cfg.BuildVariables = append(cfg.BuildVariables, *v)
			}
		}
		*dest = cfg
		return nil
	case **domain.HealthCheck:
		live, ready := domain.DefaultProbe(), domain.DefaultProbe()
		*dest = &domain.HealthCheck{Liveness: &live, Readiness: &ready}
	}
	if err := json.Unmarshal([]byte(plain), c.dest); err != nil {
		return err
	}
	if p, ok := any(*c.dest).(*domain.PublishConfig); ok && p != nil && p.Type == domain.SourceTypeImage {
		// ImagePublishConfig uses "repository" in Java and Image in Go.
		if p.Image == "" {
			p.Image = p.Repository
		}
		p.Repository = ""
	}
	return nil
}

func (c jsonColumn[T]) Value() (driver.Value, error) {
	var data any = *c.dest
	switch v := data.(type) {
	case *domain.PublishConfig:
		if v != nil && v.Type == domain.SourceTypeImage {
			p := *v
			if p.Image != "" {
				p.Repository = p.Image
			}
			p.Image = ""
			data = p
		}
	case *domain.PipelineBuildConfig:
		if v != nil && v.BuildVariables == nil {
			data = domain.PipelineBuildConfig{BuildVariables: []domain.BuildVariable{}}
		}
	}
	// Jackson stores compact JSON without HTML escaping. Rollout CAS compares
	// this exact text, including field order, against the existing TEXT column.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(data); err != nil {
		return nil, err
	}
	raw := strings.TrimSuffix(buf.String(), "\n")
	if raw == "null" {
		return nil, nil
	}
	return c.cipher.Encrypt(raw)
}
