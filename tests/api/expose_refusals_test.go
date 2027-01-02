package api_test

import (
	"net/http"
	"testing"

	"github.com/codifystudios/tidefly/tests/testkit"
)

func TestExposeNeedsADomainOfItsOwn(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	web, other := deploy(t, p, shop, "web"), deploy(t, p, shop, "other")
	expose := func(id, domain string, status int) {
		t.Helper()
		p.Client.Do(http.MethodPut, "/manifest/"+id+"/expose",
			map[string]any{"enabled": true, "domain": domain, "port": 80}).Want(status)
	}
	expose(web.ID, "", http.StatusOK)
	expose(web.ID, "web.apps.test", http.StatusOK)
	expose(other.ID, "web.apps.test", http.StatusConflict)
	expose(other.ID, "not a host", http.StatusConflict)
}

func TestDeployingATemplate(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	from := func(status int, name string, body map[string]any) {
		t.Helper()
		body["slug"], body["project_id"] = "mariadb", shop
		body["fields"] = map[string]string{"service_name": name, "db_name": "app", "db_user": "app"}
		p.Client.Do(http.MethodPost, "/manifest/from-template", body).Want(status)
	}
	from(http.StatusOK, "shop-db", map[string]any{"domain": "db.apps.test"})
	from(http.StatusOK, "shop-cache", map[string]any{"expose": true})
}
