package simple

import (
	"context"
	"sync"
	"time"
)

type ValidStruct struct {
	time.Time

	version int
}

type NoSpaceStruct struct {
	time.Time //@ diag(re`there must be an empty line separating embedded fields from regular fields`)
	version   int
}

type NotSortedStruct struct {
	version int

	time.Time //@ diag(re`embedded fields should be listed before regular fields`)
}

type MixedEmbeddedAndNotEmbedded struct {
	context.Context

	name string

	time.Time //@ diag(re`embedded fields should be listed before regular fields`)

	age int
}

type EmbeddedWithPointers struct {
	*time.Time //@ diag(re`there must be an empty line separating embedded fields from regular fields`)
	version    int
}

type ValidStructWithTags struct {
	EmbeddedWithPointers        `json:"foo"`
	MixedEmbeddedAndNotEmbedded `json:"bar"`

	D string
}

type StructWithTagsNoSpace struct {
	EmbeddedWithPointers        `json:"foo"`
	MixedEmbeddedAndNotEmbedded `json:"bar"` //@ diag(re`there must be an empty line separating embedded fields from regular fields`)
	D                           string
}

type SyncMutexEmbedded struct {
	sync.Mutex
}
