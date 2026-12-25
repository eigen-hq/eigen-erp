package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// The people of the cell, brought by the platform before they first sign in
// (SCIM 2.0, RFC 7644): what the app needs of it, users alone.

type scimUser struct {
	Schemas     []string `json:"schemas"`
	ID          string   `json:"id"`
	ExternalID  string   `json:"externalId"`
	UserName    string   `json:"userName"`
	DisplayName string   `json:"displayName,omitempty"`
	Name        struct {
		Formatted string `json:"formatted,omitempty"`
	} `json:"name"`
	Emails []struct {
		Value   string `json:"value"`
		Primary bool   `json:"primary,omitempty"`
	} `json:"emails,omitempty"`
	Language string `json:"preferredLanguage,omitempty"`
	Active   *bool  `json:"active"`
}

var scimFilter = regexp.MustCompile(`(?i)^(externalId|userName) eq "((?:[^"\\]|\\.)*)"$`)

func (a *Auth) scim(mux *http.ServeMux) {
	answer := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/scim+json")
		w.WriteHeader(status)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	refuse := func(w http.ResponseWriter, status int, detail string) {
		answer(w, status, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:Error"}, "status": strconv.Itoa(status), "detail": detail})
	}
	on := func(pattern string, f func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			t, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if subtle.ConstantTimeCompare([]byte(t), []byte(a.SCIM)) != 1 {
				refuse(w, http.StatusUnauthorized, "the key does not fit")
				return
			}
			if err := f(w, r); err != nil {
				refuse(w, http.StatusInternalServerError, err.Error())
			}
		})
	}
	type person struct {
		Sub    string `json:"sub"`
		Email  string `json:"email"`
		Name   string `json:"name"`
		Active bool   `json:"active"`
		Home   string `json:"home"`
	}
	show := func(p person) scimUser {
		u := scimUser{Schemas: []string{"urn:ietf:params:scim:schemas:core:2.0:User"}, ID: p.Sub, ExternalID: p.Sub, UserName: p.Email, DisplayName: p.Name, Language: p.Home, Active: &p.Active}
		u.Name.Formatted = p.Name
		u.Emails = append(u.Emails, struct {
			Value   string `json:"value"`
			Primary bool   `json:"primary,omitempty"`
		}{p.Email, true})
		return u
	}
	find := func(ctx context.Context, where string, args ...any) ([]person, error) {
		return store.All[person](ctx, a.DB, `SELECT sub, email, name, active, home FROM kit_person WHERE gone = 0 AND `+where, args...)
	}
	on("GET /scim/v2/Users", func(w http.ResponseWriter, r *http.Request) error {
		q := r.URL.Query()
		start, _ := strconv.Atoi(q.Get("startIndex"))
		start = max(1, start)
		count, err := strconv.Atoi(q.Get("count"))
		if err != nil || count > 200 || count < 0 {
			count = 200
		}
		where, args := "1", []any{}
		if f := q.Get("filter"); f != "" {
			m := scimFilter.FindStringSubmatch(f)
			if m == nil {
				refuse(w, http.StatusBadRequest, "only externalId eq and userName eq")
				return nil
			}
			where = "sub = ?"
			if strings.EqualFold(m[1], "userName") {
				where = "lower(email) = lower(?)"
			}
			args = append(args, strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(m[2]))
		}
		total, err := store.One[int](r.Context(), a.DB, `SELECT count(*) FROM kit_person WHERE gone = 0 AND `+where, args...)
		if err != nil {
			return err
		}
		list, err := find(r.Context(), where+` ORDER BY sub LIMIT ? OFFSET ?`, append(args, count, start-1)...)
		if err != nil {
			return err
		}
		us := []scimUser{}
		for _, p := range list {
			us = append(us, show(p))
		}
		answer(w, http.StatusOK, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:ListResponse"}, "totalResults": total, "startIndex": start, "itemsPerPage": len(us), "Resources": us})
		return nil
	})
	on("GET /scim/v2/Users/{id}", func(w http.ResponseWriter, r *http.Request) error {
		list, err := find(r.Context(), `sub = ?`, r.PathValue("id"))
		if err != nil {
			return err
		}
		if len(list) == 0 {
			refuse(w, http.StatusNotFound, "no such person")
			return nil
		}
		answer(w, http.StatusOK, show(list[0]))
		return nil
	})
	put := func(status int) func(w http.ResponseWriter, r *http.Request) error {
		return func(w http.ResponseWriter, r *http.Request) error {
			var u scimUser
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&u); err != nil || (u.ExternalID == "" && r.PathValue("id") == "") {
				refuse(w, http.StatusBadRequest, "a user with an externalId")
				return nil
			}
			p := person{Sub: u.ExternalID, Email: strings.ToLower(u.UserName), Name: u.DisplayName, Active: u.Active == nil || *u.Active, Home: tag(u.Language)}
			if p.Sub == "" {
				p.Sub = r.PathValue("id")
			}
			if p.Name == "" {
				p.Name = u.Name.Formatted
			}
			lang := ""
			if p.Home != "" {
				lang = words.Pick(p.Home)
			}
			if _, _, err := a.DB.Exec(r.Context(), `INSERT INTO kit_person (sub, email, name, active, lang, home) VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT (sub) DO UPDATE SET email = excluded.email, name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE name END, active = excluded.active, gone = 0, gone_at = '', `+spoken, p.Sub, p.Email, p.Name, p.Active, lang, p.Home); err != nil {
				return err
			}
			if !p.Active {
				a.end(r.Context(), `sub = ?`, p.Sub)
			}
			answer(w, status, show(p))
			return nil
		}
	}
	on("POST /scim/v2/Users", put(http.StatusCreated))
	on("PUT /scim/v2/Users/{id}", put(http.StatusOK))
	// Someone who left stays by name: what they did keeps its author. The rest of what the app knows
	// about them goes a month later (store.Age), in case it was a mistake.
	on("DELETE /scim/v2/Users/{id}", func(w http.ResponseWriter, r *http.Request) error {
		a.end(r.Context(), `sub = ?`, r.PathValue("id"))
		if _, _, err := a.DB.Exec(r.Context(), `UPDATE kit_person SET active = 0, gone = 1, gone_at = ? WHERE sub = ? AND gone = 0`, store.Now(), r.PathValue("id")); err != nil {
			return err
		}
		answer(w, http.StatusNoContent, nil)
		return nil
	})
}
