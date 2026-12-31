package domain

import "testing"

func TestIdentityPermissions(t *testing.T) {
	for _, tc := range []struct {
		permission Permission
		roles      string // owner, admin, operator, viewer, unknown
	}{
		{ViewSettings, "++++-"}, {ViewAgentsAndScenarios, "++++-"}, {EditAgentsAndScenarios, "++---"},
		{PublishScenarios, "++---"}, {SimulateText, "++++-"}, {StartTestCall, "+++--"},
		{CreateCampaign, "+++--"}, {StartCampaign, "++---"}, {ViewMaskedHistory, "++++-"},
		{ViewFullHistory, "+++--"}, {ReadTranscript, "+++--"}, {ViewAnalytics, "++++-"},
		{ConfigureIntegrationsAndNumbers, "++---"}, {ManageStaff, "++---"}, {EditSettings, "++---"},
		{ManageAdmins, "+----"}, {ReadAudit, "++---"}, {ManageBilling, "+----"},
		{TransferOwnership, "+----"}, {DeleteOrganization, "+----"}, {RestoreOrganization, "+----"},
		{"read_integration_secret", "-----"}, {"", "-----"},
	} {
		for i, role := range []Role{Owner, Admin, Operator, Viewer, "member"} {
			if role.Allows(tc.permission) != (tc.roles[i] == '+') {
				t.Errorf("%s / %s", role, tc.permission)
			}
		}
	}
}
