package noalibi

import (
	"testing"
	"time"
)

func TestTrialAndReferralDurations(t *testing.T) {
	if trialDuration != 48*time.Hour {
		t.Fatalf("trialDuration = %s, want 48h", trialDuration)
	}
	if referralBonusDuration != 10*time.Minute {
		t.Fatalf("referralBonusDuration = %s, want 10m test bonus", referralBonusDuration)
	}
}

func TestMainMenuHasOnlyTwoRequiredActions(t *testing.T) {
	menu := mainMenu()
	if menu == nil || len(menu.InlineKeyboard) != 2 {
		t.Fatalf("main menu rows = %d, want exactly 2", len(menu.InlineKeyboard))
	}
	if len(menu.InlineKeyboard[0]) != 1 || menu.InlineKeyboard[0][0].Text != "🔌 Подключить" {
		t.Fatal("first main-menu action must be 🔌 Подключить")
	}
	if len(menu.InlineKeyboard[1]) != 1 || menu.InlineKeyboard[1][0].Text != "🎬 Демонстрация работы бота" {
		t.Fatal("second main-menu action must be 🎬 Демонстрация работы бота")
	}
}
