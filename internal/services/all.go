package services

import (
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/team"
	"github.com/Andr0id88/hivemind/internal/worklist"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// All is every service the frontend calls, sharing one hub.
func All(hub *overview.Hub) []application.Service {
	ws := workspace.Default()
	runner := NewRunner(hub)
	sessions := NewSessionsService(hub)
	sessions.ws = ws
	p := prefs.Open(filepath.Join(hub.Paths.Data, "prefs.json"))
	marks := worklist.OpenMarks(filepath.Join(hub.Paths.Data, "marks.json"))
	sessions.marks = marks
	inbox := NewInboxService(hub, sessions, p)
	settingsSvc := NewSettingsService(p, hub.Paths.Data)
	terminals := NewTerminalService(ws)
	terminals.settings = settingsSvc.st
	terminals.prompts = filepath.Join(hub.Paths.Data, "prompts")
	recovery := newRecoveryService(filepath.Join(hub.Paths.Data, "workspace.json"), terminals, hub)
	reviews := NewReviewService(hub, runner)
	notifier := NewNotifyService(hub, runner, inbox)
	ov := NewOverviewService(hub)
	ov.notice = notifier.Problem
	pair := NewPairService(hub, ws, terminals)
	pair.settings = settingsSvc.st
	councils := NewCouncilService(hub, runner)
	councils.settings = settingsSvc.st
	developer := newDeveloperService(p, terminals, runner)
	updates := newUpdateService(hub.Paths.Data, developer)
	updates.automatic = func() bool { return settingsSvc.st.Bool("updates.check") }
	knowledgeSvc := NewKnowledgeService(hub, runner)
	knowledgeSvc.settings = settingsSvc.st
	health := NewInstallHealthService(hub, ov, settingsSvc)
	health.notifyProblem = notifier.Problem
	boards := NewBoardService(hub, runner, inbox, reviews, ws, terminals)
	return []application.Service{
		application.NewService(ov),
		application.NewService(sessions),
		application.NewService(terminals),
		application.NewService(recovery),
		application.NewService(&BrowserService{}),
		application.NewService(pair),
		application.NewService(&TeamService{launcher: team.Launcher{WS: ws, Data: hub.Paths.Data}}),
		application.NewService(&DirectoryService{projectsRoot: func() string { return settingsSvc.st.String("projects.root") }}),
		application.NewService(NewModelService(hub)),
		application.NewService(NewAnalyticsService(hub)),
		application.NewService(NewConfigService(hub)),
		application.NewService(knowledgeSvc),
		application.NewService(NewApprovalsService(hub.Paths.Data)),
		application.NewService(NewHiveService(hub, runner)),
		application.NewService(NewPipelineService(hub, runner)),
		application.NewService(&PrefsService{p: p}),
		application.NewService(settingsSvc),
		application.NewService(health),
		application.NewService(NewPromptService(p, marks, settingsSvc.st, ws)),
		application.NewService(NewPromptImprovementService(runner)),
		application.NewService(inbox),
		application.NewService(NewTaskService(hub, inbox, terminals, reviews)),
		application.NewService(NewCheckpointService(hub, terminals, inbox)),
		application.NewService(NewPublicationService(hub, inbox)),
		application.NewService(NewIssueService(hub, inbox, runner, boards)),
		application.NewService(reviews),
		application.NewService(NewConflictService(hub)),
		application.NewService(boards),
		application.NewService(NewUserConfigService()),
		application.NewService(NewPasteService(hub)),
		application.NewService(newVoiceService(hub.Paths.Data)),
		application.NewService(NewPreviewService(hub)),
		application.NewService(NewTakeoverService(hub)),
		application.NewService(councils),
		application.NewService(NewCorrectionsService(hub)),
		application.NewService(NewSourceService(hub)),
		application.NewService(NewCommandsService(hub)),
		application.NewService(NewRecordService(hub, p)),
		application.NewService(NewBrainService(hub, runner, settingsSvc.st)),
		application.NewService(updates),
		application.NewService(developer),
		application.NewService(notifier),
	}
}
