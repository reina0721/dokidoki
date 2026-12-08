// Package store implements engine-agnostic datastore persistence, schema
// preparation, hotcache-backed glossary lookups, and asset-use scanning for
// domains.wiki.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	entriesCollection   = "wiki-entries"
	proposalsCollection = "wiki-proposals"
	revisionsCollection = "wiki-revisions"
)

// Schema declares collections and indexes exclusively owned by domains.wiki.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "wiki",
		Order:    26,
		Suborder: 4,
		Collections: []datastore.CollectionSpec{
			{
				Name: entriesCollection,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "wiki_entries_entry_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("entryId")},
						Unique: true,
					},
					{
						Name:   "wiki_entries_slug_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("slug")},
						Unique: true,
					},
					{
						Name: "wiki_entries_status_aliases",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.MultikeyKey("aliases"),
						},
					},
					{
						Name: "wiki_entries_status_category_updated",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("category"),
							datastore.DescKey("updatedAt"),
							datastore.DescKey("entryId"),
						},
					},
					{
						Name: "wiki_entries_status_tags_updated",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.MultikeyKey("tagIds"),
							datastore.DescKey("updatedAt"),
							datastore.DescKey("entryId"),
						},
					},
					{
						Name: "wiki_entries_creator_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("creatorAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: proposalsCollection,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "wiki_proposals_proposal_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("proposalId")},
						Unique: true,
					},
					{
						Name: "wiki_proposals_entry_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("entryId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "wiki_proposals_proposer_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("proposerAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: revisionsCollection,
				Indexes: []datastore.IndexSpec{
					{
						Name: "wiki_revisions_entry_number_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("entryId"),
							datastore.DescKey("revisionNumber"),
						},
						Unique: true,
					},
					{
						Name: "wiki_revisions_editor_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("editorAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
		},
	}
}
