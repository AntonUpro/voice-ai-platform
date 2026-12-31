package domain

type Role string

const (
	Owner    Role = "owner"
	Admin    Role = "admin"
	Operator Role = "operator"
	Viewer   Role = "viewer"
)

type Permission string

const (
	ViewSettings                    Permission = "view_settings"
	ViewAgentsAndScenarios          Permission = "view_agents_and_scenarios"
	ViewDrafts                      Permission = "view_drafts"
	PreviewVoice                    Permission = "preview_voice"
	EditAgentsAndScenarios          Permission = "edit_agents_and_scenarios"
	PublishScenarios                Permission = "publish_scenarios"
	SimulateText                    Permission = "simulate_text"
	StartTestCall                   Permission = "start_test_call"
	CreateCampaign                  Permission = "create_campaign"
	StartCampaign                   Permission = "start_campaign"
	ViewMaskedHistory               Permission = "view_masked_history"
	ViewFullHistory                 Permission = "view_full_history"
	ReadTranscript                  Permission = "read_transcript"
	ViewAnalytics                   Permission = "view_analytics"
	ConfigureIntegrationsAndNumbers Permission = "configure_integrations_and_numbers"
	ManageStaff                     Permission = "manage_staff"
	EditSettings                    Permission = "edit_settings"
	ManageAdmins                    Permission = "manage_admins"
	ReadAudit                       Permission = "read_audit"
	ManageBilling                   Permission = "manage_billing"
	TransferOwnership               Permission = "transfer_ownership"
	DeleteOrganization              Permission = "delete_organization"
	RestoreOrganization             Permission = "restore_organization"
)

func (r Role) Allows(p Permission) bool {
	switch p {
	case ViewSettings, ViewAgentsAndScenarios, SimulateText, ViewMaskedHistory, ViewAnalytics:
		return r == Owner || r == Admin || r == Operator || r == Viewer
	case ViewDrafts, PreviewVoice, StartTestCall, CreateCampaign, ViewFullHistory, ReadTranscript:
		return r == Owner || r == Admin || r == Operator
	case EditAgentsAndScenarios, PublishScenarios, StartCampaign, ConfigureIntegrationsAndNumbers, ManageStaff, EditSettings, ReadAudit:
		return r == Owner || r == Admin
	case ManageAdmins, ManageBilling, TransferOwnership, DeleteOrganization, RestoreOrganization:
		return r == Owner
	default:
		return false
	}
}

// CanManage applies to both the current and proposed role.
func (r Role) CanManage(target Role) bool {
	switch target {
	case Operator, Viewer:
		return r.Allows(ManageStaff)
	case Admin:
		return r.Allows(ManageAdmins)
	default:
		return false
	}
}

func (r Role) AssignableRoles() []string {
	roles := []string{}
	for _, target := range []Role{Admin, Operator, Viewer} {
		if r.CanManage(target) {
			roles = append(roles, string(target))
		}
	}
	return roles
}
