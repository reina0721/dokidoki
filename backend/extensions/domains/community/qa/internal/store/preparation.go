// Package store implements engine-agnostic datastore persistence, schema declaration,
// and asset-use scanning exclusively owned by domains.qa.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

const (
	bountyAuditCollection     = "qa-bounty-reconciliation"
	questionsCollection       = "qa-questions"
	answersCollection         = "qa-answers"
	answerRevisionsCollection = "qa-answer-revisions"
	answerVotesCollection     = "qa-answer-votes"
	invitationsCollection     = "qa-invitations"
)

// Schema declares collections and indexes exclusively owned by domains.qa.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "qa",
		Order:    25,
		Suborder: 7,
		Collections: []datastore.CollectionSpec{
			{Name: bountyAuditCollection},
			{
				Name: questionsCollection,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "questionId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("questionId")},
						Unique: true,
					},
					{
						Name: "qa_questions_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("questionId"),
						},
					},
					{
						Name: "qa_questions_status_hot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("hotScore"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("questionId"),
						},
					},
					{
						Name: "qa_questions_status_bounty",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("bountyCoins"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("questionId"),
						},
					},
					{
						Name: "qa_questions_bounty_expire",
						Keys: []datastore.IndexKey{
							datastore.AscKey("bountyStatus"),
							datastore.AscKey("bountyExpiresAt"),
							datastore.AscKey("questionId"),
						},
					},
					{
						Name: "qa_questions_author_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("questionId"),
						},
					},
					{
						Name: "qa_questions_author_uid_status",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorUid"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "qa_questions_topics_status",
						Keys: []datastore.IndexKey{
							datastore.MultikeyKey("topics"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "qa_questions_tags_status",
						Keys: []datastore.IndexKey{
							datastore.MultikeyKey("tagIds"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: answersCollection,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "answerId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("answerId")},
						Unique: true,
					},
					{
						// Strictly enforces max 1 active answer per user per question at the database layer.
						Name: "qa_answers_question_author_active_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("questionId"),
							datastore.AscKey("authorAccountId"),
						},
						Unique:        true,
						PartialFilter: datastore.Eq("status", api.AnswerStatusActive),
					},
					{
						Name: "qa_answers_question_weighted",
						Keys: []datastore.IndexKey{
							datastore.AscKey("questionId"),
							datastore.AscKey("status"),
							datastore.DescKey("accepted"),
							datastore.AscKey("collapsed"),
							datastore.DescKey("weightedScore"),
							datastore.AscKey("createdAt"),
							datastore.AscKey("answerId"),
						},
					},
					{
						Name: "qa_answers_question_latest",
						Keys: []datastore.IndexKey{
							datastore.AscKey("questionId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("answerId"),
						},
					},
					{
						Name: "qa_answers_question_votes",
						Keys: []datastore.IndexKey{
							datastore.AscKey("questionId"),
							datastore.AscKey("status"),
							datastore.DescKey("netVotes"),
							datastore.AscKey("createdAt"),
							datastore.AscKey("answerId"),
						},
					},
					{
						Name: "qa_answers_author_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("answerId"),
						},
					},
				},
			},
			{
				Name: answerRevisionsCollection,
				Indexes: []datastore.IndexSpec{
					{
						Name: "qa_answer_revisions_answer_rev_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("answerId"),
							datastore.AscKey("revisionNumber"),
						},
						Unique: true,
					},
					{
						Name: "qa_answer_revisions_question_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("questionId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: answerVotesCollection,
				Indexes: []datastore.IndexSpec{
					{
						Name: "qa_answer_votes_answer_account_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("answerId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "qa_answer_votes_account_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: invitationsCollection,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "invitationId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("invitationId")},
						Unique: true,
					},
					{
						Name: "qa_invitations_question_invitee_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("questionId"),
							datastore.AscKey("inviteeAccountId"),
						},
						Unique: true,
					},
					{
						Name: "qa_invitations_question_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("questionId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "qa_invitations_invitee_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("inviteeAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
		},
	}
}
