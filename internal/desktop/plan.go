package desktop

import "time"

// Plan is the subscription somebody is on, how much of what it limits they
// hold, and what of theirs is over it.
type Plan struct {
	// Subscription is the one they are on, none when the platform's own limits
	// are the only ones.
	Subscription *Subscription `json:"subscription"`

	Usage Usage    `json:"usage"`
	Over  []Excess `json:"over"`
}

// Subscription is what somebody on it may hold.
type Subscription struct {
	Name   string `json:"name"`
	Quotas Quotas `json:"quotas"`
}

// Quotas are what a subscription limits: what it does not is as much as the
// platform allows.
type Quotas struct {
	VMs       *VMQuota       `json:"vms"`
	Snapshots *SnapshotQuota `json:"snapshots"`
	Uploads   *UploadQuota   `json:"uploads"`
}

// VMQuota is how many VMs may be held, and what each may be given at most.
type VMQuota struct {
	Max    int    `json:"max"`
	CPUs   int    `json:"cpus"`
	Memory uint64 `json:"memory"`
	Disk   uint64 `json:"disk"`

	Enforcement Enforcement `json:"enforcement"`
}

// SnapshotQuota is how many snapshots may be kept.
type SnapshotQuota struct {
	Max int `json:"max"`

	Enforcement Enforcement `json:"enforcement"`
}

// UploadQuota is how large a file may be, and how many may be kept: as many
// as one likes when Max is 0.
type UploadQuota struct {
	Largest int64 `json:"max_size"`
	Max     int   `json:"max"`

	Enforcement Enforcement `json:"enforcement"`
}

// Enforcement is what becomes of what is over a quota: it is kept, or, when
// it is hard, stopped or deleted once its grace has passed.
type Enforcement struct {
	Mode   string `json:"mode"`
	Action string `json:"action"`
	Grace  int64  `json:"grace_seconds"`
}

// What becomes of what is over a quota, and how much it is insisted on.
const (
	EnforcementHard = "hard"

	ExcessKept    = "keep"
	ExcessStopped = "stop"
	ExcessDeleted = "delete"
)

// Usage is how much somebody holds of what a subscription limits.
type Usage struct {
	VMs       int `json:"vms"`
	Snapshots int `json:"snapshots"`
	Files     int `json:"files"`
}

// The kinds of what is over a subscription, and why it is.
const (
	ExcessVM       = "vm"
	ExcessSnapshot = "snapshot"
	ExcessFile     = "file"

	ExcessCount = "count"
	ExcessSize  = "size"
)

// Excess is something over a subscription's limits: why it is, and what
// becomes of it, when it is to or once it did.
type Excess struct {
	Kind   string `json:"kind"`
	UUID   string `json:"uuid"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Action string `json:"action"`

	DueAt      time.Time `json:"due_at"`
	EnforcedAt time.Time `json:"enforced_at"`
}
