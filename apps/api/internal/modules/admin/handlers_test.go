package admin

import (
	"net/http/httptest"
	"testing"
)

func TestValidation(t *testing.T) {
	if !validUsername("siswa.001") || validUsername("ab") || validUsername("nama pengguna") { t.Fatal("username validation failed") }
	if !validUUID("0f8fad5b-d9cb-469f-a165-70867728950e") || validUUID("not-a-uuid") { t.Fatal("uuid validation failed") }
	if !validRole("teacher") || validRole("root") { t.Fatal("role validation failed") }
	if !validClass("X IPA 1", "10") || validClass("", "10") { t.Fatal("class validation failed") }
}

func TestPaginationBounds(t *testing.T) {
	r:=httptest.NewRequest("GET","/users?limit=900&offset=-2",nil)
	limit,offset:=pagination(r)
	if limit!=200||offset!=0{t.Fatalf("got limit=%d offset=%d",limit,offset)}
}
