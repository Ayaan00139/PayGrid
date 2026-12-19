package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Ayaan00139/PayGrid/internal/platform/config"
)

func TestEnvReportsEveryProblem(t *testing.T){
	vars:=map[string]string{"PORT":"eighty", "MODE":"fast", "NAME":" "}
	env:=config.New(func(key string) (string, bool) {
		v, ok:=vars[key]
		return v, ok
	})

	port:=env.Int("PORT",8080)
	env.OneOf("MODE", "safe", "safe", "strict")
	env.Required("NAME")
	timeout:=env.Duration("TIMEOUT", 5*time.Second)

	if port!=8080 || timeout!=5*time.Second{
		t.Errorf("got port %d and timeout %s, but wanted the defaults", port, timeout)
	}

	err:=env.Err()
	if err==nil{
		t.Fatal("want atleast one error, got nil")
	}

	// fails if the error only has one problem not all
	for _, key :=range []string{"PORT", "MODE", "NAME"} {
		if !strings.Contains(err.Error(), key+":"){
			t.Errorf("error doesnt mention %s: \n%v", key, err)
		}
	}
}
