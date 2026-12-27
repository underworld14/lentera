package practice_test

import (
	"math"
	"testing"

	"app/practice"
)

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestExpectedFollowsTheEloFormula(t *testing.T) {
	if e := practice.Expected(1000, 1000); e != 0.5 {
		t.Errorf("equal ratings: %v", e)
	}
	// 400 points less makes the pass 10 times more likely than the fail.
	if e := practice.Expected(1000, 600); !near(e, 10.0/11) {
		t.Errorf("easy problem: %v", e)
	}
	// About 147 points below the user gives the target of 70%.
	if e := practice.Expected(1000, 852.8); !near(e, practice.TargetSuccess) {
		t.Errorf("target problem: %v", e)
	}
}

func TestUpdateEloMovesTheRatingsTheOtherWay(t *testing.T) {
	user, problem := practice.UpdateElo(1000, 1000, true)
	if user != 16 || problem != -8 {
		t.Errorf("pass at 50%%: %v %v", user, problem)
	}
	user, problem = practice.UpdateElo(1000, 852.8, false)
	if !near(user, -22.4) || !near(problem, 11.2) {
		t.Errorf("fail at 70%%: %v %v", user, problem)
	}
}

func TestUserRatingIsTheMeanOfTheConcepts(t *testing.T) {
	ratings := map[string]float64{"loops": 1100}
	if r := practice.UserRating(ratings, []string{"loops", "strings"}); r != 1050 {
		t.Errorf("rating = %v", r)
	}
	if r := practice.UserRating(ratings, nil); r != 1000 {
		t.Errorf("no concepts = %v", r)
	}
}

func TestRoleFollowsTheMeanRating(t *testing.T) {
	cases := []struct {
		ratings map[string]float64
		want    string
	}{
		{nil, "Beginner"},
		{map[string]float64{"loops": 850}, "Beginner"},
		{map[string]float64{"loops": 900}, "Junior"},
		{map[string]float64{"loops": 1000, "maps": 1300}, "Practitioner"},
		{map[string]float64{"loops": 1300}, "Professional"},
		{map[string]float64{"loops": 1500}, "Expert"},
	}
	for _, c := range cases {
		if got := practice.Role(c.ratings); got != c.want {
			t.Errorf("Role(%v) = %q, want %q", c.ratings, got, c.want)
		}
	}
}

func TestDifficultyFollowsTheChanceToPass(t *testing.T) {
	if d := practice.Difficulty(0.85); d != "Easy" {
		t.Errorf("0.85: %q", d)
	}
	if d := practice.Difficulty(practice.TargetSuccess); d != "Medium" {
		t.Errorf("target: %q", d)
	}
	if d := practice.Difficulty(0.4); d != "Hard" {
		t.Errorf("0.4: %q", d)
	}
}
