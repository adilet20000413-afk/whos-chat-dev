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

func TestValidWebUITokenRejectsExamplesAndWeakValues(t *testing.T) {
	for _, token := range []string{
		"",
		"short-secret",
		"replace_with_a_random_secret_at_least_32_characters",
		"change_me_web_token_12345678901234567890",
		"your_secret_123456789012345678901234567890",
	} {
		if validWebUIToken(token) {
			t.Errorf("placeholder or weak web token accepted: %q", token)
		}
	}
	if !validWebUIToken("f09be762cfa6400bbbd4e8a7d44fc8e12d7721a8c36d5c99") {
		t.Fatal("random 48-character secret rejected")
	}
}
