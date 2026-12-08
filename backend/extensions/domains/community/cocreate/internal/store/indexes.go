package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

const (
	colPolls           = "cocreate-polls"
	colPollVotes       = "cocreate-poll-votes"
	colDebates         = "cocreate-debates"
	colDebateStances   = "cocreate-debate-stances"
	colDebateComments  = "cocreate-debate-comments"
	colDebateDanmaku   = "cocreate-debate-danmaku"
	colForms           = "cocreate-forms"
	colFormSubmissions = "cocreate-form-submissions"
	colFormExports     = "cocreate-form-exports"
	colRemixNodes      = "cocreate-remix-nodes"
)

func collectionSpecs() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name: colPolls,
			Indexes: []datastore.IndexSpec{
				{Name: "pollId_unique", Keys: []datastore.IndexKey{datastore.AscKey("pollId")}, Unique: true},
				{Name: "status_created", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.DescKey("createdAt")}},
				{Name: "creator_created", Keys: []datastore.IndexKey{datastore.AscKey("creatorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colPollVotes,
			Indexes: []datastore.IndexSpec{
				{Name: "poll_account_unique", Keys: []datastore.IndexKey{datastore.AscKey("pollId"), datastore.AscKey("accountId")}, Unique: true},
				{Name: "poll_created", Keys: []datastore.IndexKey{datastore.AscKey("pollId"), datastore.DescKey("createdAt")}},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colDebates,
			Indexes: []datastore.IndexSpec{
				{Name: "debateId_unique", Keys: []datastore.IndexKey{datastore.AscKey("debateId")}, Unique: true},
				{Name: "status_created", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.DescKey("createdAt")}},
				{Name: "creator_created", Keys: []datastore.IndexKey{datastore.AscKey("creatorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colDebateStances,
			Indexes: []datastore.IndexSpec{
				{Name: "debate_account_unique", Keys: []datastore.IndexKey{datastore.AscKey("debateId"), datastore.AscKey("accountId")}, Unique: true},
				{Name: "account_updated", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("updatedAt")}},
			},
		},
		{
			Name: colDebateComments,
			Indexes: []datastore.IndexSpec{
				{Name: "commentId_unique", Keys: []datastore.IndexKey{datastore.AscKey("commentId")}, Unique: true},
				{Name: "debate_stance_created", Keys: []datastore.IndexKey{datastore.AscKey("debateId"), datastore.AscKey("stance"), datastore.DescKey("createdAt")}},
				{Name: "debate_created", Keys: []datastore.IndexKey{datastore.AscKey("debateId"), datastore.DescKey("createdAt")}},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colDebateDanmaku,
			Indexes: []datastore.IndexSpec{
				{Name: "danmakuId_unique", Keys: []datastore.IndexKey{datastore.AscKey("danmakuId")}, Unique: true},
				{Name: "debate_stance_created", Keys: []datastore.IndexKey{datastore.AscKey("debateId"), datastore.AscKey("stance"), datastore.DescKey("createdAt")}},
				{Name: "debate_created", Keys: []datastore.IndexKey{datastore.AscKey("debateId"), datastore.DescKey("createdAt")}},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colForms,
			Indexes: []datastore.IndexSpec{
				{Name: "formId_unique", Keys: []datastore.IndexKey{datastore.AscKey("formId")}, Unique: true},
				{Name: "kind_status_created", Keys: []datastore.IndexKey{datastore.AscKey("kind"), datastore.AscKey("status"), datastore.DescKey("createdAt")}},
				{Name: "owner_created", Keys: []datastore.IndexKey{datastore.AscKey("ownerAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colFormSubmissions,
			Indexes: []datastore.IndexSpec{
				{Name: "submissionId_unique", Keys: []datastore.IndexKey{datastore.AscKey("submissionId")}, Unique: true},
				{
					Name:   "form_account_submitted_unique",
					Keys:   []datastore.IndexKey{datastore.AscKey("formId"), datastore.AscKey("accountId")},
					Unique: true,
					PartialFilter: datastore.And(
						datastore.Eq("status", api.SubmissionStatusSubmitted),
						datastore.Eq("enforceOnePerUser", true),
					),
				},
				{Name: "form_status_created", Keys: []datastore.IndexKey{datastore.AscKey("formId"), datastore.AscKey("status"), datastore.DescKey("createdAt")}},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colFormExports,
			Indexes: []datastore.IndexSpec{
				{Name: "exportId_unique", Keys: []datastore.IndexKey{datastore.AscKey("exportId")}, Unique: true},
				{Name: "form_owner_created", Keys: []datastore.IndexKey{datastore.AscKey("formId"), datastore.AscKey("ownerAccountId"), datastore.DescKey("createdAt")}},
				{Name: "owner_created", Keys: []datastore.IndexKey{datastore.AscKey("ownerAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colRemixNodes,
			Indexes: []datastore.IndexSpec{
				{Name: "work_unique", Keys: []datastore.IndexKey{datastore.AscKey("workKind"), datastore.AscKey("workId")}, Unique: true},
				{Name: "parent_created", Keys: []datastore.IndexKey{datastore.AscKey("parentKind"), datastore.AscKey("parentId"), datastore.DescKey("createdAt")}},
				{Name: "root_depth_created", Keys: []datastore.IndexKey{datastore.AscKey("rootKind"), datastore.AscKey("rootId"), datastore.AscKey("depth"), datastore.AscKey("createdAt")}},
				{Name: "ancestors_depth", Keys: []datastore.IndexKey{datastore.MultikeyKey("ancestors"), datastore.AscKey("depth")}},
				{Name: "author_created", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
	}
}
