package ui

import (
	"context"

	"github.com/xxww0098/tulai/internal/provider"
)

func getBrowserStateBridge() BrowserStateDTO {
	return (&BrowserService{app: getApp()}).GetBrowserState(context.Background())
}

func setPlatformAccountsDisabledBridge(platform string, disabled bool) {
	(&BrowserService{app: getApp()}).SetPlatformAccountsDisabled(context.Background(), platform, disabled)
}

func getShellStateBridge() ShellStateDTO {
	return (&CoreService{app: getApp()}).GetShellState(context.Background())
}

func setTabBridge(tab int) {
	(&CoreService{app: getApp()}).SetTab(context.Background(), tab)
}

func setDarkThemeBridge(dark bool) {
	(&CoreService{app: getApp()}).SetDarkTheme(context.Background(), dark)
}

func setNavFoldedBridge(folded bool) {
	(&CoreService{app: getApp()}).SetNavFolded(context.Background(), folded)
}

func setLogOpenBridge(open bool) {
	(&CoreService{app: getApp()}).SetLogOpen(context.Background(), open)
}

func getLogsStateBridge() LogsStateDTO {
	return (&CoreService{app: getApp()}).GetLogsState(context.Background())
}

func wizardStateBridge() WizardStateDTO {
	return (&CoreService{app: getApp()}).WizardState(context.Background())
}

func finishWizardBridge() {
	(&CoreService{app: getApp()}).FinishWizard(context.Background())
}

func wizardActionBridge(ctx context.Context, action, value string) error {
	return (&CoreService{app: getApp()}).WizardAction(ctx, action, value)
}

func getPromptsStateBridge() PromptsStateDTO {
	return (&PromptsService{app: getApp()}).GetPromptsState(context.Background())
}

func createNewPromptBridge(name, kindLbl, body string) {
	(&PromptsService{app: getApp()}).CreateNewPrompt(context.Background(), name, kindLbl, body)
}

func getSettingsStateBridge() SettingsStateDTO {
	return (&SettingsService{app: getApp()}).GetSettingsState(context.Background())
}

func setSettingFieldBridge(field, value string) {
	(&SettingsService{app: getApp()}).SetSettingField(context.Background(), field, value)
}

func setProviderSettingBridge(id provider.ID, field, value string) {
	(&SettingsService{app: getApp()}).SetProviderSetting(context.Background(), string(id), field, value)
}

func saveSettingsNowBridge() {
	(&SettingsService{app: getApp()}).SaveSettingsNow(context.Background())
}

func getWorkbenchStateBridge() WorkbenchStateDTO {
	return (&WorkbenchService{app: getApp()}).GetWorkbenchState(context.Background())
}

func setWorkbenchFieldBridge(field, value string) {
	(&WorkbenchService{app: getApp()}).SetWorkbenchField(context.Background(), field, value)
}

func setPlatformSelectedBridge(platform string, on bool) {
	(&WorkbenchService{app: getApp()}).SetPlatformSelected(context.Background(), platform, on)
}

func clearWashedWorkbenchSourcesBridge() {
	(&WorkbenchService{app: getApp()}).ClearWashedWorkbenchSources(context.Background())
}

func setGalleryOpenBridge(open bool) {
	(&WorkbenchService{app: getApp()}).SetGalleryOpen(context.Background(), open)
}

func requeueDoneTasksBridge(taskIndices []int) {
	(&WorkbenchService{app: getApp()}).RequeueDoneTasks(context.Background(), taskIndices)
}

func undoRequeueTasksBridge() {
	(&WorkbenchService{app: getApp()}).UndoRequeueTasks(context.Background())
}

func clearWorkbenchResultsBridge() {
	(&WorkbenchService{app: getApp()}).ClearWorkbenchResults(context.Background())
}
