-- +goose Up
-- The only code paths allowed to cross tenant boundaries. Each runs as app_definer
-- (BYPASSRLS), pins search_path, derives the acting user from app.user_id (never from an
-- argument), and writes its own audit entry.
--
-- Custom SQLSTATEs (mapped in platform/errs):
--   U0001 not_found   U0002 conflict   U0003 forbidden   U0004 append_only   U0005 validation

-- +goose StatementBegin
CREATE FUNCTION app_find_user_id(p_subject text) RETURNS uuid
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = public, pg_temp
AS $$ SELECT id FROM users WHERE auth_subject = p_subject $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION app_upsert_user(p_subject text, p_email text, p_name text) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
  v_id uuid;
BEGIN
  IF coalesce(p_subject, '') = '' OR coalesce(p_email, '') = '' THEN
    RAISE EXCEPTION 'subject and email are required' USING ERRCODE = 'U0005';
  END IF;
  INSERT INTO users (auth_subject, email, name)
  VALUES (p_subject, lower(p_email), coalesce(p_name, ''))
  ON CONFLICT (auth_subject) DO UPDATE
    SET email = EXCLUDED.email,
        name  = CASE WHEN EXCLUDED.name <> '' THEN EXCLUDED.name ELSE users.name END
    WHERE users.email IS DISTINCT FROM EXCLUDED.email
       OR (EXCLUDED.name <> '' AND users.name IS DISTINCT FROM EXCLUDED.name)
  RETURNING id INTO v_id;
  IF v_id IS NULL THEN
    SELECT id INTO v_id FROM users WHERE auth_subject = p_subject;
  END IF;
  RETURN v_id;
END
$$;
-- +goose StatementEnd

-- Creates a workspace with the current user as owner, plus its numbering counters.
-- +goose StatementBegin
CREATE FUNCTION app_create_workspace(p_name text, p_slug text, p_currency text,
                                     p_source text, p_request_id text) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
  v_user uuid := app_current_user();
  v_id   uuid;
BEGIN
  IF v_user IS NULL THEN
    RAISE EXCEPTION 'no current user' USING ERRCODE = 'U0003';
  END IF;
  INSERT INTO workspaces (name, slug, currency)
  VALUES (p_name, p_slug, coalesce(nullif(p_currency, ''), 'LKR'))
  RETURNING id INTO v_id;

  INSERT INTO memberships (user_id, workspace_id, role) VALUES (v_user, v_id, 'owner');
  INSERT INTO workspace_counters (tenant_id, kind) VALUES (v_id, 'invoice'), (v_id, 'quote');
  INSERT INTO audit_log (actor_type, actor_id, tenant_id, action, target_type, target_id,
                         source, request_id, metadata)
  VALUES ('user', v_user, v_id, 'workspace.created', 'workspace', v_id::text,
          p_source, coalesce(p_request_id, ''),
          jsonb_build_object('name', p_name, 'slug', p_slug));
  RETURN v_id;
END
$$;
-- +goose StatementEnd

-- Accepts an invite for the current user. The invite email must match the user's email.
-- +goose StatementBegin
CREATE FUNCTION app_accept_invite(p_token_hash bytea, p_source text, p_request_id text) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
  v_user  uuid := app_current_user();
  v_email text;
  v_inv   workspace_invites%ROWTYPE;
BEGIN
  IF v_user IS NULL THEN
    RAISE EXCEPTION 'no current user' USING ERRCODE = 'U0003';
  END IF;
  SELECT email INTO v_email FROM users WHERE id = v_user;

  SELECT * INTO v_inv FROM workspace_invites
  WHERE token_hash = p_token_hash
  FOR UPDATE;

  -- Unknown, expired, used and revoked invites are indistinguishable to the caller.
  IF NOT FOUND OR v_inv.accepted_at IS NOT NULL OR v_inv.revoked_at IS NOT NULL
     OR v_inv.expires_at <= now() THEN
    RAISE EXCEPTION 'invite not found' USING ERRCODE = 'U0001';
  END IF;
  IF v_inv.email <> v_email THEN
    RAISE EXCEPTION 'invite was sent to a different email' USING ERRCODE = 'U0003';
  END IF;
  IF EXISTS (SELECT 1 FROM memberships WHERE user_id = v_user AND workspace_id = v_inv.workspace_id) THEN
    RAISE EXCEPTION 'already a member' USING ERRCODE = 'U0002';
  END IF;

  INSERT INTO memberships (user_id, workspace_id, role) VALUES (v_user, v_inv.workspace_id, v_inv.role);
  UPDATE workspace_invites SET accepted_at = now(), accepted_by = v_user WHERE id = v_inv.id;
  INSERT INTO audit_log (actor_type, actor_id, tenant_id, action, target_type, target_id,
                         source, request_id, metadata)
  VALUES ('user', v_user, v_inv.workspace_id, 'invite.accepted', 'invite', v_inv.id::text,
          p_source, coalesce(p_request_id, ''), jsonb_build_object('role', v_inv.role));
  RETURN v_inv.workspace_id;
END
$$;
-- +goose StatementEnd

-- ALTER ... OWNER requires the new owner to hold CREATE on the schema. Grant it only for
-- the ownership transfer, then take it back: app_definer must never create objects.
GRANT CREATE ON SCHEMA public TO app_definer;
ALTER FUNCTION app_find_user_id(text) OWNER TO app_definer;
ALTER FUNCTION app_upsert_user(text, text, text) OWNER TO app_definer;
ALTER FUNCTION app_create_workspace(text, text, text, text, text) OWNER TO app_definer;
ALTER FUNCTION app_accept_invite(bytea, text, text) OWNER TO app_definer;
REVOKE CREATE ON SCHEMA public FROM app_definer;

REVOKE ALL ON FUNCTION app_find_user_id(text), app_upsert_user(text, text, text),
  app_create_workspace(text, text, text, text, text), app_accept_invite(bytea, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app_find_user_id(text), app_upsert_user(text, text, text),
  app_create_workspace(text, text, text, text, text), app_accept_invite(bytea, text, text) TO app_rw;

-- +goose Down
DROP FUNCTION app_accept_invite(bytea, text, text);
DROP FUNCTION app_create_workspace(text, text, text, text, text);
DROP FUNCTION app_upsert_user(text, text, text);
DROP FUNCTION app_find_user_id(text);
