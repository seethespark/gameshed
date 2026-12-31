package admin

import "gameshed/internal/rbac"

// What an administrator may do. Each page and each change needs one of these.
const (
	AccountsManage = "accounts.manage"
	AuditRead      = "audit.read"
	ConcernsManage = "concerns.manage"
	ErrorsRead     = "errors.read"
	EvidenceManage = "evidence.manage"
	FeedbackRead   = "feedback.read"
	GatesManage    = "gates.manage"
	GroupsManage   = "groups.manage"
	InsightsRead   = "insights.read"
	SettingsManage = "settings.manage"
	UsageRead      = "usage.read"
	VotesRead      = "votes.read"
)

// Administrator is the built-in role. It always has every permission.
const Administrator = "Administrator"

// Roles is every permission and the built-in role. Players hold no role.
func Roles() *rbac.Registry {
	return rbac.NewRegistry().Declare(AccountsManage, AuditRead, ConcernsManage, ErrorsRead, EvidenceManage, FeedbackRead, GatesManage, GroupsManage, InsightsRead,
		SettingsManage, UsageRead, VotesRead).Seed(rbac.Seed{Name: Administrator, All: true})
}
