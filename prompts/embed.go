// Package prompts embeds versioned prompt templates.
package prompts

import _ "embed"

// CompanionV1 is the version 1 Companion system prompt.
//
//go:embed companion/v1.md
var CompanionV1 string

// CompanionV2 is the version 2 Companion system prompt. It adds healthy
// challenge, behavioral adaptive style, and framework guidance.
//
//go:embed companion/v2.md
var CompanionV2 string

// CompanionV3 is the version 3 Companion system prompt. It adds rules for
// writing that is not about the present.
//
//go:embed companion/v3.md
var CompanionV3 string

// CompanionV4 is the previous Companion system prompt. It adds the habit
// trackers the user allowed, rules for talking about habits, and a ban on
// detox and medication advice.
//
//go:embed companion/v4.md
var CompanionV4 string

// CompanionV5 is the previous Companion system prompt. It answers why and what to
// do with reasons and concrete steps, may name a theory once with its strength of
// support, and always gives a number with crisis help.
//
//go:embed companion/v5.md
var CompanionV5 string

// CompanionV6 is the previous Companion system prompt. It helps from a first
// story when there is nothing else to go on.
//
//go:embed companion/v6.md
var CompanionV6 string

// CompanionV7 is the active Companion system prompt. It may use the age, gender
// and city a person chose to share.
//
//go:embed companion/v7.md
var CompanionV7 string

// CompanionVersion is stored with generated assistant messages and jobs.
const CompanionVersion = "companion/v7"

// ReferenceTermV1 names the concept behind a question, so it can be looked up
// without the person's words leaving the server.
//
//go:embed companion/reference_term_v1.md
var ReferenceTermV1 string

// ConversationSummaryV1 is the rolling conversation summary prompt.
//
//go:embed conversation_summary/v1.md
var ConversationSummaryV1 string

// ConversationSummaryVersion is stored with generated summaries.
const ConversationSummaryVersion = "conversation_summary/v1"

// MemoryExtractionV1 is the version 1 memory extraction system prompt.
//
//go:embed memory_extraction/v1.md
var MemoryExtractionV1 string

// MemoryExtractionV2 is the version 2 memory extraction system prompt. It
// supports both journal entries and user messages.
//
//go:embed memory_extraction/v2.md
var MemoryExtractionV2 string

// MemoryExtractionV3 is the active memory extraction system prompt. It keeps
// past, resolved, and hypothetical writing from being stored as current.
//
//go:embed memory_extraction/v3.md
var MemoryExtractionV3 string

// MemoryExtractionVersion is recorded in extraction job metadata.
const MemoryExtractionVersion = "memory_extraction/v3"

// SafetyClassifierV1 judges whether one Companion message describes risk.
//
//go:embed safety_classifier/v1.md
var SafetyClassifierV1 string

// SafetyClassifierVersion is stored with replies the classifier raised.
const SafetyClassifierVersion = "safety_classifier/v1"

// ThemeExtractionV1 names the subjects one journal entry is about.
//
//go:embed theme_extraction/v1.md
var ThemeExtractionV1 string

// ThemeExtractionVersion is recorded in extraction logs.
const ThemeExtractionVersion = "theme_extraction/v1"

// InsightV1 is the version 1 insight generation system prompt.
//
//go:embed insight/v1.md
var InsightV1 string

// InsightV2 is the version 2 insight generation system prompt. It adds framework
// selection and Life Priority guidance without changing the output schema.
//
//go:embed insight/v2.md
var InsightV2 string

// InsightV3 is the version 3 insight generation system prompt. It adds rules
// for writing that is not about the present.
//
//go:embed insight/v3.md
var InsightV3 string

// InsightV4 is the previous insight generation system prompt. It adds the habit
// trackers the user allowed, as background that is never evidence, and the same
// rules for talking about habits as the Companion.
//
//go:embed insight/v4.md
var InsightV4 string

// InsightV5 is the active insight generation system prompt. It suggests efforts
// to try and reads earlier insights and saved steps, so it does not repeat.
//
//go:embed insight/v5.md
var InsightV5 string

// InsightLensV1 adds the theory behind an insight, from search results.
//
//go:embed insight/lens_v1.md
var InsightLensV1 string

// InsightVersion is stored with generated insights and jobs.
const InsightVersion = "insight/v5"

// JournalAnalysisV1 is the version 1 per-entry journal analysis system prompt.
//
//go:embed journal_analysis/v1.md
var JournalAnalysisV1 string

// JournalAnalysisV2 is the active per-entry journal analysis system prompt. It
// adds rules for writing that is not about the present.
//
//go:embed journal_analysis/v2.md
var JournalAnalysisV2 string

// JournalAnalysisVersion is stored with generated journal analyses.
const JournalAnalysisVersion = "journal_analysis/v2"

// TimelineProposalsV1 is the system prompt for the weekly life timeline
// suggestions.
//
//go:embed timeline/proposals_v1.md
var TimelineProposalsV1 string

// ConversationTitleV1 is the system prompt that names an unnamed chat.
//
//go:embed companion/title_v1.md
var ConversationTitleV1 string
