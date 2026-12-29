package domain

import "strings"

type Environment struct {
	ID                  string
	Name                string
	KubernetesApiServer *KubernetesApiServer
	WorkNamespace       string
	BuildStorageClass   string
	ImageRepository     *ImageRepository
	GitCredential       *GitCredential
}

type KubernetesApiServer struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

type ImageRepository struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (r *ImageRepository) HasCredentials() bool {
	if r == nil {
		return false
	}
	return r.URL != "" && r.Username != "" && r.Password != ""
}

type GitCredential struct {
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
}

func (g *GitCredential) IsEmpty() bool {
	if g == nil {
		return true
	}
	return strings.TrimSpace(g.Username) == "" &&
		strings.TrimSpace(g.Password) == "" &&
		strings.TrimSpace(g.PrivateKey) == ""
}
