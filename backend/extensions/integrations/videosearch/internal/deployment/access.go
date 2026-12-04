package deployment

import (
	"context"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
)

// AccessSettings binds independent credentials to the same video index.
type AccessSettings struct {
	Read, Write transport.Settings
	Split       bool
	Budget      dependency.Policy
}

func LoadAccess(ctx context.Context, section configport.Section) (AccessSettings, error) {
	budget, err := dependency.LoadPolicy(section, "VIDEO_INDEX_DEPENDENCY_POLICY", "DEPENDENCY_ELASTICVIDEO_POLICY")
	if err != nil {
		return AccessSettings{}, err
	}
	if err := ctx.Err(); err != nil {
		return AccessSettings{}, err
	}
	readUser, _ := section.Lookup("ELASTICSEARCH_READ_USERNAME")
	readPass, _ := section.Lookup("ELASTICSEARCH_READ_PASSWORD")
	writeUser, _ := section.Lookup("ELASTICSEARCH_WRITE_USERNAME")
	writePass, _ := section.Lookup("ELASTICSEARCH_WRITE_PASSWORD")
	if readUser == "" && readPass == "" && writeUser == "" && writePass == "" {
		shared, err := transport.Load(ctx, section)
		return AccessSettings{Read: shared, Budget: budget}, err
	}
	for _, field := range []struct{ key, value string }{
		{"ELASTICSEARCH_READ_USERNAME", readUser}, {"ELASTICSEARCH_READ_PASSWORD", readPass}, {"ELASTICSEARCH_WRITE_USERNAME", writeUser}, {"ELASTICSEARCH_WRITE_PASSWORD", writePass},
	} {
		if field.value == "" {
			return AccessSettings{}, &configport.FieldError{Field: field.key}
		}
	}
	hosts, _ := section.Lookup("ELASTICSEARCH_CLUSTER_HOST")
	name, _ := section.Lookup("ELASTICSEARCH_VIDEO_INDEX")
	if err := transport.ValidateIndex(name); err != nil {
		return AccessSettings{}, err
	}
	return AccessSettings{
		Read:  transport.Settings{Hosts: hosts, Index: name, User: readUser, Password: readPass},
		Write: transport.Settings{Hosts: hosts, Index: name, User: writeUser, Password: writePass}, Split: true, Budget: budget,
	}, nil
}
