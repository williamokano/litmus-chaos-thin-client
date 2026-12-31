package litmus

import (
	"context"
	"fmt"
)

// ImageRegistryType tells if a registry needs a login.
type ImageRegistryType string

// Types of an image registry.
const (
	ImageRegistryTypePublic  ImageRegistryType = "public"
	ImageRegistryTypePrivate ImageRegistryType = "private"
)

// ImageRegistrySpec tells where the images of experiments come from. Name, Repository
// and Type are mandatory.
type ImageRegistrySpec struct {
	// Name is the address of the registry, such as "docker.io".
	Name string `json:"imageRegistryName"`
	// Repository is the account in the registry, such as "litmuschaos".
	Repository string            `json:"imageRepoName"`
	Type       ImageRegistryType `json:"imageRegistryType"`
	// SecretName and SecretNamespace locate the pull secret of a private registry.
	SecretName      string `json:"secretName"`
	SecretNamespace string `json:"secretNamespace"`
	// IsDefault tells that these are the settings that come with Litmus.
	IsDefault bool `json:"isDefault"`
}

// ImageRegistry is the image registry of a project. Every project has exactly one,
// created along with it.
type ImageRegistry struct {
	Audit
	ID        string            `json:"imageRegistryID"`
	ProjectID string            `json:"projectID"`
	Spec      ImageRegistrySpec `json:"imageRegistryInfo"`
}

// GetImageRegistry returns the image registry of a project.
func (c *Client) GetImageRegistry(ctx context.Context, projectID string) (*ImageRegistry, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	registry, err := c.graphql[ImageRegistry](ctx, "getImageRegistry", `query ($projectID: String!) {
		getImageRegistry(projectID: $projectID) {
			imageRegistryID projectID createdAt updatedAt isRemoved
			imageRegistryInfo { imageRegistryName imageRepoName imageRegistryType secretName secretNamespace isDefault }
		}
	}`, map[string]any{"projectID": projectID})
	if err != nil {
		return nil, fmt.Errorf("get image registry of project %s: %w", projectID, err)
	}
	return &registry, nil
}

// UpdateImageRegistry replaces the settings of the image registry of a project.
func (c *Client) UpdateImageRegistry(ctx context.Context, projectID string, spec ImageRegistrySpec) error {
	if err := require("project ID", projectID, "registry name", spec.Name, "registry repository", spec.Repository, "registry type", string(spec.Type)); err != nil {
		return err
	}
	// The server wants the ID, and reports success when it is wrong.
	registry, err := c.GetImageRegistry(ctx, projectID)
	if err != nil {
		return err
	}
	_, err = c.graphql[ImageRegistry](ctx, "updateImageRegistry", `mutation ($projectID: String!, $id: String!, $info: ImageRegistryInput!) {
		updateImageRegistry(projectID: $projectID, imageRegistryID: $id, imageRegistryInfo: $info) { imageRegistryID }
	}`, map[string]any{"projectID": projectID, "id": registry.ID, "info": struct {
		ImageRegistrySpec
		Enabled bool `json:"enableRegistry"`
	}{spec, true}})
	if err != nil {
		return fmt.Errorf("update image registry of project %s: %w", projectID, err)
	}
	return nil
}
