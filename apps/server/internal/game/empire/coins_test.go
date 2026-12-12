/*
===========================================================================

coins_test.go - the accounts' Empire coins

===========================================================================
*/

package empire

import "testing"

// coinTestDayMs is one day on the purses' clock.
const coinTestDayMs = int64(24 * 60 * 60 * 1000)

func TestCoinsAreEarnedUpToTheDaysNumberAndAgainTheNextDay(t *testing.T) {
	coins, err := OpenCoins("")
	if err != nil {
		t.Fatal(err)
	}
	key := CoinKey("d", "a")
	for i := 1; i <= 3; i++ {
		purse, earned, err := coins.Earn(key, 3, 1000)
		if err != nil || !earned || purse.Balance != i || purse.Earned != i {
			t.Fatalf("coin %d: %+v %v %v", i, purse, earned, err)
		}
	}
	if purse, earned, _ := coins.Earn(key, 3, 2000); earned || purse.Balance != 3 {
		t.Fatalf("a fourth coin on a day of three: %+v %v", purse, earned)
	}
	if purse := coins.Purse(key, coinTestDayMs+1); purse.Balance != 3 || purse.Earned != 0 {
		t.Fatalf("the next morning: %+v", purse)
	}
	if purse, earned, _ := coins.Earn(key, 3, coinTestDayMs+1); !earned || purse.Balance != 4 || purse.Earned != 1 {
		t.Fatalf("the next day's first coin: %+v %v", purse, earned)
	}
	if purse := coins.Purse(CoinKey("d", "b"), 1000); purse.Balance != 0 {
		t.Fatalf("another account's purse: %+v", purse)
	}
}

func TestCoinsAreSpentOnlyWhenThereAreEnoughAndARefundIsNotEarning(t *testing.T) {
	coins, err := OpenCoins("")
	if err != nil {
		t.Fatal(err)
	}
	key := CoinKey("d", "a")
	for range 2 {
		if _, _, err := coins.Earn(key, 2, 0); err != nil {
			t.Fatal(err)
		}
	}
	if spent, err := coins.Spend(key, 3, 0); spent || err != nil {
		t.Fatalf("three of two were spent: %v %v", spent, err)
	}
	if spent, _ := coins.Spend(key, -1, 0); spent {
		t.Fatal("a negative price was taken")
	}
	if spent, err := coins.Spend(key, 2, 0); !spent || err != nil {
		t.Fatalf("two of two: %v %v", spent, err)
	}
	if err := coins.Refund(key, 2, 0); err != nil {
		t.Fatal(err)
	}
	if purse := coins.Purse(key, 0); purse.Balance != 2 || purse.Earned != 2 {
		t.Fatalf("after the refund: %+v", purse)
	}
	// The day is still full: a refund must not open it again.
	if _, earned, _ := coins.Earn(key, 2, 0); earned {
		t.Fatal("a coin was earned on a full day")
	}
}

func TestCoinsSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	coins, err := OpenCoins(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := CoinKey("d", "a")
	if _, _, err := coins.Earn(key, 5, 1000); err != nil {
		t.Fatal(err)
	}
	again, err := OpenCoins(dir)
	if err != nil {
		t.Fatal(err)
	}
	if purse := again.Purse(key, 2000); purse.Balance != 1 || purse.Earned != 1 {
		t.Fatalf("after the restart: %+v", purse)
	}
}

func TestCoinsCountFullStacksAndKeepWhatIsLeftForTheNextSale(t *testing.T) {
	coins, err := OpenCoins("")
	if err != nil {
		t.Fatal(err)
	}
	key := CoinKey("d", "a")
	// A coin takes 3 stacks, 2 coins a day. One stack is no coin yet.
	if purse, given, _ := coins.Count(key, 1, 3, 2, 0); given != 0 || purse.Stacks != 1 || purse.Balance != 0 {
		t.Fatalf("one stack: %+v, %d coins", purse, given)
	}
	// Four more make five: one coin, two stacks wait.
	if purse, given, _ := coins.Count(key, 4, 3, 2, 0); given != 1 || purse.Stacks != 2 || purse.Earned != 1 {
		t.Fatalf("five stacks: %+v, %d coins", purse, given)
	}
	// Ten more would be four coins; the day has room for one, and what
	// is over is not saved up for tomorrow.
	if purse, given, _ := coins.Count(key, 10, 3, 2, 0); given != 1 || purse.Stacks != 0 || purse.Balance != 2 {
		t.Fatalf("a full day: %+v, %d coins", purse, given)
	}
	if purse, given, _ := coins.Count(key, 9, 3, 2, 0); given != 0 || purse.Stacks != 0 || purse.Balance != 2 {
		t.Fatalf("stacks on a full day: %+v, %d coins", purse, given)
	}
	if purse, given, _ := coins.Count(key, 3, 3, 2, coinTestDayMs); given != 1 || purse.Balance != 3 || purse.Earned != 1 {
		t.Fatalf("the next day: %+v, %d coins", purse, given)
	}
}
