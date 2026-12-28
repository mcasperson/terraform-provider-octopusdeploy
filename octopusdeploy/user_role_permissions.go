package octopusdeploy

import "strings"

// Permission names from the server's Permission enum (2027.0.13664), split by
// scope using PermissionExtensionMethods.SystemOnlyPermissions / MixedScopePermissions.
// Space grants accept every permission except system-only ones that are not mixed-scope;
// system grants accept only system-only and mixed-scope permissions.
var userRolePermissions = []string{"AdministerSystem", "ProjectEdit", "ProjectView", "ProjectCreate", "ProjectDelete", "ProcessView", "ProcessEdit", "VariableEdit", "VariableEditUnscoped", "VariableView", "VariableViewUnscoped", "ReleaseCreate", "ReleaseView", "ReleaseEdit", "ReleaseDelete", "DefectReport", "DefectResolve", "DeploymentCreate", "DeploymentDelete", "DeploymentView", "EnvironmentView", "EnvironmentCreate", "EnvironmentEdit", "EnvironmentDelete", "MachineCreate", "MachineEdit", "MachineView", "MachineDelete", "ArtifactView", "ArtifactCreate", "ArtifactEdit", "ArtifactDelete", "FeedView", "EventView", "LibraryVariableSetView", "LibraryVariableSetCreate", "LibraryVariableSetEdit", "LibraryVariableSetDelete", "ProjectGroupView", "ProjectGroupCreate", "ProjectGroupEdit", "ProjectGroupDelete", "TeamCreate", "TeamView", "TeamEdit", "TeamDelete", "UserView", "UserInvite", "UserRoleView", "UserRoleEdit", "TaskView", "TaskCreate", "TaskCancel", "TaskEdit", "TaskPrioritize", "InterruptionView", "InterruptionSubmit", "InterruptionViewSubmitResponsible", "BuiltInFeedPush", "BuiltInFeedAdminister", "BuiltInFeedDownload", "ActionTemplateView", "ActionTemplateCreate", "ActionTemplateEdit", "ActionTemplateDelete", "LifecycleCreate", "LifecycleView", "LifecycleEdit", "LifecycleDelete", "AccountView", "AccountEdit", "AccountCreate", "AccountDelete", "TenantCreate", "TenantEdit", "TenantView", "TenantDelete", "TagSetCreate", "TagSetEdit", "TagSetDelete", "TelemetryView", "MachinePolicyCreate", "MachinePolicyView", "MachinePolicyEdit", "MachinePolicyDelete", "ProxyCreate", "ProxyView", "ProxyEdit", "ProxyDelete", "SubscriptionCreate", "SubscriptionView", "SubscriptionEdit", "SubscriptionDelete", "TriggerCreate", "TriggerView", "TriggerEdit", "TriggerDelete", "CertificateView", "CertificateCreate", "CertificateEdit", "CertificateDelete", "CertificateExportPrivateKey", "UserEdit", "ConfigureServer", "FeedEdit", "WorkerView", "WorkerEdit", "SpaceEdit", "SpaceView", "SpaceDelete", "SpaceCreate", "BuildInformationPush", "BuildInformationAdminister", "RunbookView", "RunbookEdit", "RunbookSnapshotCreate", "RunbookRunView", "RunbookRunDelete", "RunbookRunCreate", "GitCredentialView", "GitCredentialEdit", "EventRetentionDelete", "EventRetentionView", "InsightsReportView", "InsightsReportCreate", "InsightsReportEdit", "InsightsReportDelete", "DeploymentFreezeAdminister", "TargetTagView", "TargetTagAdminister", "PlatformHubView", "PlatformHubEdit", "RetentionAdminister", "FeatureToggleEdit", "ApprovalRuleAdminister", "SshKnownHostsAdminister", "SshKnownHostsView", "AiAgentTranscriptView", "DeployedResourceAdminister"}

var userRoleSystemOnlyPermissions = map[string]bool{"AdministerSystem": true, "ConfigureServer": true, "UserEdit": true, "UserRoleEdit": true, "UserRoleView": true, "UserView": true, "UserInvite": true, "SpaceView": true, "SpaceEdit": true, "SpaceCreate": true, "SpaceDelete": true, "TelemetryView": true, "EventRetentionDelete": true, "EventRetentionView": true, "DeploymentFreezeAdminister": true, "PlatformHubView": true, "PlatformHubEdit": true, "SshKnownHostsAdminister": true, "SshKnownHostsView": true}
var userRoleMixedScopePermissions = map[string]bool{"TeamView": true, "TeamEdit": true, "TeamCreate": true, "TeamDelete": true, "EventView": true, "TaskCancel": true, "TaskCreate": true, "TaskEdit": true, "TaskView": true}

var userRolePermissionByLower = func() map[string]string {
	m := make(map[string]string, len(userRolePermissions))
	for _, p := range userRolePermissions {
		m[strings.ToLower(p)] = p
	}
	return m
}()
