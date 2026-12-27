"""Comprehensive tests for .github/workflows/sod-check.yml.

These tests extract and execute the exact Python implementation embedded in
.github/workflows/sod-check.yml (preventing any drift between workflow YAML
and tested logic) and also validate the workflow YAML security invariants.
"""

from __future__ import annotations

import hashlib
import json
import os
import re
import stat
import subprocess
import sys
import tempfile
import textwrap
import types
import unittest
from pathlib import Path
from typing import Any


REPO_ROOT = Path(__file__).resolve().parents[3]
WORKFLOW_PATH = REPO_ROOT / ".github" / "workflows" / "sod-check.yml"

REPO = "antoniolg/factory-api-lab01"
REPO_ID = 1500480739
SERVER_URL = "https://github.com"
DEFAULT_BRANCH = "main"
WORKFLOW_SIGNER_PATH = ".github/workflows/issue-to-pr.yml"
PREDICATE_TYPE = "https://factory-campus.devexpert.io/attestations/issue-to-pr/v1"
OIDC_ISSUER = "https://token.actions.githubusercontent.com"

SHA_A = "a" * 40
SHA_B = "b" * 40
SHA_PR6 = "83f5c1bd830fbd4c6e4d779c082da83359818eb5"

ALICE = {"id": 101, "login": "alice", "type": "User"}
BOB = {"id": 102, "login": "bob", "type": "User"}
CAROL = {"id": 103, "login": "carol", "type": "User"}
DAVE = {"id": 104, "login": "dave", "type": "User"}
STRANGER = {"id": 105, "login": "stranger", "type": "User"}
APP_BOT = {"id": 372375130, "login": "antoniolg-factory-agent[bot]", "type": "Bot"}
OTHER_BOT = {"id": 49699333, "login": "dependabot[bot]", "type": "Bot"}


def extract_embedded_python(workflow_text: str) -> str:
    """Extract the python3 -I - <<'PY' ... PY block from the workflow YAML."""
    lines = workflow_text.splitlines()
    start_idx = None
    indent = 0
    for idx, line in enumerate(lines):
        m = re.match(r"^(\s*)python3 -I - <<'PY'\s*$", line)
        if m:
            start_idx = idx + 1
            indent = len(m.group(1))
            break
    if start_idx is None:
        raise AssertionError("Could not find python3 -I - <<'PY' block in sod-check.yml")

    body_lines: list[str] = []
    for line in lines[start_idx:]:
        if line == (" " * indent) + "PY":
            break
        if line == "":
            body_lines.append("")
        elif line.startswith(" " * indent):
            body_lines.append(line[indent:])
        else:
            raise AssertionError(f"Unexpected indentation inside embedded Python block: {line!r}")
    else:
        raise AssertionError("Unterminated PY heredoc in sod-check.yml")

    return "\n".join(body_lines) + "\n"


def load_workflow_module() -> types.ModuleType:
    wf_text = WORKFLOW_PATH.read_text(encoding="utf-8")
    source = extract_embedded_python(wf_text)
    mod = types.ModuleType("sod_check_workflow")
    mod.__file__ = str(WORKFLOW_PATH)
    sys.modules[mod.__name__] = mod
    exec(compile(source, str(WORKFLOW_PATH), "exec"), mod.__dict__)
    return mod


SOD = load_workflow_module()


def make_pr(
    *,
    number: int = 10,
    head_sha: str = SHA_A,
    head_ref: str = "feat/demo",
    user: dict[str, Any] = ALICE,
    body: str = "",
    head_repo_id: int = REPO_ID,
    base_repo_id: int = REPO_ID,
    commits_count: int = 1,
) -> dict[str, Any]:
    return {
        "number": number,
        "state": "open",
        "user": user,
        "body": body,
        "commits": commits_count,
        "head": {"sha": head_sha, "ref": head_ref, "repo": {"id": head_repo_id, "full_name": REPO}},
        "base": {"ref": DEFAULT_BRANCH, "repo": {"id": base_repo_id, "full_name": REPO}},
    }


def make_commit(sha: str, author: dict[str, Any] | None, committer: dict[str, Any] | None = None) -> dict[str, Any]:
    return {
        "sha": sha,
        "author": author,
        "committer": committer if committer is not None else author,
    }


def make_review(
    review_id: int,
    user: dict[str, Any] | None,
    state: str,
    commit_id: str,
    submitted_at: str,
) -> dict[str, Any]:
    return {
        "id": review_id,
        "user": user,
        "state": state,
        "commit_id": commit_id,
        "submitted_at": submitted_at,
    }


def make_run_attempt(
    *,
    run_id: int,
    attempt: int,
    actor: dict[str, Any],
    triggering_actor: dict[str, Any],
    status: str = "completed",
    conclusion: str | None = "success",
    path: str = WORKFLOW_SIGNER_PATH,
    event: str = "workflow_dispatch",
    head_branch: str = DEFAULT_BRANCH,
    repo_id: int = REPO_ID,
    workflow_id: int = 464110420,
) -> dict[str, Any]:
    return {
        "id": run_id,
        "run_attempt": attempt,
        "workflow_id": workflow_id,
        "path": path,
        "event": event,
        "status": status,
        "conclusion": conclusion,
        "head_branch": head_branch,
        "repository": {"id": repo_id, "full_name": REPO},
        "actor": actor,
        "triggering_actor": triggering_actor,
    }


def make_verified_attestation(
    *,
    repo_id: int = REPO_ID,
    pr_number: int = 6,
    head_sha: str = SHA_A,
    issue_number: int = 1,
    run_id: int = 51964079348,
    run_attempt: int = 1,
    cert_run_id: int | None = None,
    cert_run_attempt: int | None = None,
    signer_ref: str = "refs/heads/main",
    signer_path: str = WORKFLOW_SIGNER_PATH,
    runner_env: str = "github-hosted",
    trigger: str = "workflow_dispatch",
    predicate_type: str = PREDICATE_TYPE,
    oidc_issuer: str = OIDC_ISSUER,
    subject_sha256: str | None = None,
) -> dict[str, Any]:
    if subject_sha256 is None:
        subject_sha256 = hashlib.sha256(
            SOD.build_canonical_subject_bytes(repo_id, pr_number, head_sha)
        ).hexdigest()
    c_run_id = run_id if cert_run_id is None else cert_run_id
    c_attempt = run_attempt if cert_run_attempt is None else cert_run_attempt
    signer_uri = f"{SERVER_URL}/{REPO}/{signer_path}@{signer_ref}"
    return {
        "verificationResult": {
            "signature": {
                "certificate": {
                    "issuer": oidc_issuer,
                    "sourceRepositoryIdentifier": str(repo_id),
                    "sourceRepositoryURI": f"{SERVER_URL}/{REPO}",
                    "sourceRepositoryRef": signer_ref,
                    "githubWorkflowRepository": REPO,
                    "githubWorkflowRef": signer_ref,
                    "githubWorkflowTrigger": trigger,
                    "buildTrigger": trigger,
                    "buildSignerURI": signer_uri,
                    "subjectAlternativeName": signer_uri,
                    "runnerEnvironment": runner_env,
                    "runInvocationURI": f"{SERVER_URL}/{REPO}/actions/runs/{c_run_id}/attempts/{c_attempt}",
                }
            },
            "statement": {
                "_type": "https://in-toto.io/Statement/v1",
                "predicateType": predicate_type,
                "subject": [
                    {
                        "name": "pr-head-subject.json",
                        "digest": {"sha256": subject_sha256},
                    }
                ],
                "predicate": {
                    "repository_id": repo_id,
                    "issue_number": issue_number,
                    "pr_number": pr_number,
                    "head_sha": head_sha,
                    "run_id": run_id,
                    "run_attempt": run_attempt,
                },
            },
        }
    }


class MockGitHubCLI:
    def __init__(
        self,
        *,
        routes: dict[str, Any],
        attestation_responses: list[tuple[bool, list[dict[str, Any]], str]] | None = None,
    ) -> None:
        self.routes = dict(routes)
        self.attestation_responses = list(attestation_responses or [])
        self.attestation_calls = 0
        self.posted_statuses: list[tuple[str, dict[str, Any]]] = []

    def api_json(
        self,
        endpoint: str,
        *,
        method: str = "GET",
        payload: dict[str, Any] | None = None,
        paginate: bool = False,
        allow_404: bool = False,
    ) -> Any:
        if method == "POST" and "/statuses/" in endpoint:
            self.posted_statuses.append((endpoint, payload or {}))
            return {"id": 1, **(payload or {})}

        if endpoint not in self.routes:
            if allow_404:
                return None
            raise SOD.SoDBlockError(f"Error al consultar la API de GitHub ({method} {endpoint}): HTTP 404")

        val = self.routes[endpoint]
        if isinstance(val, Exception):
            raise val
        return val

    def verify_attestation(
        self,
        *,
        subject_path: str,
        repo: str,
        predicate_type: str,
        signer_workflow: str,
        source_ref: str,
        oidc_issuer: str,
    ) -> tuple[bool, list[dict[str, Any]], str]:
        self.attestation_calls += 1
        if not self.attestation_responses:
            return False, [], "HTTP 404: Not Found (no attestations)"
        idx = min(self.attestation_calls - 1, len(self.attestation_responses) - 1)
        return self.attestation_responses[idx]


def run_eval(
    gh: MockGitHubCLI,
    *,
    pr_number: int = 10,
    event_head_sha: str = SHA_A,
    event_name: str = "pull_request",
    event_action: str = "synchronize",
    agent_app_slug: str = "",
    retry_attempts: int = 1,
    retry_delay_seconds: float = 0.0,
) -> tuple[bool, str, Any, Any]:
    return SOD.evaluate_sod(
        gh,
        server_url=SERVER_URL,
        repo=REPO,
        repo_id=REPO_ID,
        pr_number=pr_number,
        event_head_sha=event_head_sha,
        event_name=event_name,
        event_action=event_action,
        agent_app_slug=agent_app_slug,
        expected_workflow_path=WORKFLOW_SIGNER_PATH,
        expected_predicate_type=PREDICATE_TYPE,
        expected_oidc_issuer=OIDC_ISSUER,
        retry_attempts=retry_attempts,
        retry_delay_seconds=retry_delay_seconds,
    )


class WorkflowSecurityContractTests(unittest.TestCase):
    def setUp(self) -> None:
        self.wf_text = WORKFLOW_PATH.read_text(encoding="utf-8")

    def test_triggers_match_exact_requirements(self) -> None:
        self.assertRegex(
            self.wf_text,
            r"pull_request:\n\s+types:\n\s+- opened\n\s+- synchronize\n\s+- reopened\n\s+- edited",
        )
        self.assertRegex(
            self.wf_text,
            r"pull_request_review:\n\s+types:\n\s+- submitted\n\s+- dismissed",
        )

    def test_minimal_permissions_and_zero_secrets_or_checkout(self) -> None:
        self.assertIn("\npermissions: {}\n", self.wf_text)
        self.assertIn("actions: read", self.wf_text)
        self.assertIn("attestations: read", self.wf_text)
        self.assertIn("contents: read", self.wf_text)
        self.assertIn("pull-requests: read", self.wf_text)
        self.assertIn("statuses: write", self.wf_text)

        # Must NOT have write permissions other than statuses: write.
        write_perms = re.findall(r"^\s*([a-z-]+):\s*write\s*$", self.wf_text, flags=re.MULTILINE)
        self.assertEqual(write_perms, ["statuses"])

        # Must NOT checkout code, use private keys, or enter agent-publisher environment.
        self.assertNotIn("actions/checkout", self.wf_text)
        self.assertNotIn("create-github-app-token", self.wf_text)
        self.assertNotIn("AGENT_APP_PRIVATE_KEY", self.wf_text)
        self.assertNotIn("environment:", self.wf_text)
        self.assertNotIn("secrets.", self.wf_text)

    def test_external_actions_pinned_by_full_sha_if_present(self) -> None:
        uses_lines = re.findall(r"^\s*uses:\s*([^\s#]+)", self.wf_text, flags=re.MULTILINE)
        for ref in uses_lines:
            self.assertRegex(
                ref,
                r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*@[0-9a-f]{40}$",
                f"External action not pinned by full 40-char SHA: {ref}",
            )

    def test_no_expression_injection_inside_run_block_and_ignores_lanzado_por(self) -> None:
        embedded = extract_embedded_python(self.wf_text)
        self.assertNotIn("${{", embedded)
        self.assertNotIn("Lanzado-por", embedded)
        self.assertNotIn("lanzado-por", embedded.lower())
        self.assertIn('STATUS_CONTEXT: "sod-check"', self.wf_text)
        self.assertIn("EVENT_HEAD_SHA: ${{ github.event.pull_request.head.sha }}", self.wf_text)

    def test_canonical_subject_matches_issue_to_pr_jq_digest(self) -> None:
        # Digest verified live against PR #6 produced by issue-to-pr.yml.
        raw = SOD.build_canonical_subject_bytes(1500480739, 6, SHA_PR6)
        self.assertEqual(
            hashlib.sha256(raw).hexdigest(),
            "c3e404bb52d51e0faaf60dbd1d2f81dc21e6ea103076cd4290fc3d682d0f3d3c",
        )


class HumanPRSoDTests(unittest.TestCase):
    def _base_routes(
        self,
        *,
        pr: dict[str, Any],
        commits: list[dict[str, Any]],
        reviews: list[dict[str, Any]],
        perms: dict[str, dict[str, Any] | None] | None = None,
    ) -> dict[str, Any]:
        routes: dict[str, Any] = {
            f"repos/{REPO}": {"id": REPO_ID, "default_branch": DEFAULT_BRANCH},
            f"repos/{REPO}/pulls/{pr['number']}": pr,
            f"repos/{REPO}/pulls/{pr['number']}/commits?per_page=100": [commits],
            f"repos/{REPO}/pulls/{pr['number']}/reviews?per_page=100": [reviews],
        }
        for login, perm_obj in (perms or {}).items():
            if perm_obj is not None:
                routes[f"repos/{REPO}/collaborators/{login}/permission"] = perm_obj
        return routes

    def test_human_pr_approved_by_independent_maintainer_passes(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_A, user=ALICE)
        gh = MockGitHubCLI(
            routes=self._base_routes(
                pr=pr,
                commits=[make_commit(SHA_A, ALICE)],
                reviews=[make_review(1, CAROL, "APPROVED", SHA_A, "2026-12-27T10:00:00Z")],
                perms={"carol": {"permission": "write", "role_name": "maintain"}},
            )
        )
        passed, msg, prov, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_A)
        self.assertTrue(passed, msg)
        self.assertEqual(prov.pr_kind, "human")
        self.assertIn("@carol", msg)
        self.assertIn("maintain", msg)

    def test_human_pr_without_approvals_blocks(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_A, user=ALICE)
        gh = MockGitHubCLI(
            routes=self._base_routes(pr=pr, commits=[make_commit(SHA_A, ALICE)], reviews=[])
        )
        passed, msg, _, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_A)
        self.assertFalse(passed)
        self.assertIn("falta al menos una aprobación vigente", msg)

    def test_human_pr_self_approval_and_fake_lanzado_por_blocked(self) -> None:
        pr = make_pr(
            number=10,
            head_sha=SHA_A,
            user=ALICE,
            body="Lanzado-por: @bob\n",
        )
        gh = MockGitHubCLI(
            routes=self._base_routes(
                pr=pr,
                commits=[make_commit(SHA_A, ALICE)],
                reviews=[make_review(1, ALICE, "APPROVED", SHA_A, "2026-12-27T10:00:00Z")],
                perms={"alice": {"permission": "admin", "role_name": "admin"}},
            )
        )
        passed, msg, _, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_A)
        self.assertFalse(passed)
        self.assertIn("@alice", msg)
        self.assertIn("solicitante", msg)

    def test_human_pr_commit_executor_cannot_approve(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_B, user=ALICE, commits_count=2)
        gh = MockGitHubCLI(
            routes=self._base_routes(
                pr=pr,
                commits=[make_commit(SHA_A, ALICE), make_commit(SHA_B, BOB)],
                reviews=[make_review(1, BOB, "APPROVED", SHA_B, "2026-12-27T10:00:00Z")],
                perms={"bob": {"permission": "admin", "role_name": "admin"}},
            )
        )
        passed, msg, _, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_B)
        self.assertFalse(passed)
        self.assertIn("@bob", msg)
        self.assertIn("ejecutor", msg)

    def test_human_pr_unprivileged_or_bot_reviewer_blocked(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_A, user=ALICE)
        gh = MockGitHubCLI(
            routes=self._base_routes(
                pr=pr,
                commits=[make_commit(SHA_A, ALICE)],
                reviews=[
                    make_review(1, STRANGER, "APPROVED", SHA_A, "2026-12-27T10:00:00Z"),
                    make_review(2, OTHER_BOT, "APPROVED", SHA_A, "2026-12-27T10:01:00Z"),
                ],
                perms={"stranger": {"permission": "read", "role_name": "read"}},
            )
        )
        passed, msg, _, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_A)
        self.assertFalse(passed)
        self.assertIn("@stranger", msg)
        self.assertIn("revisor no habilitado", msg)

    def test_human_pr_stale_approval_blocked(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_B, user=ALICE, commits_count=2)
        gh = MockGitHubCLI(
            routes=self._base_routes(
                pr=pr,
                commits=[make_commit(SHA_A, ALICE), make_commit(SHA_B, ALICE)],
                reviews=[make_review(1, CAROL, "APPROVED", SHA_A, "2026-12-27T10:00:00Z")],
                perms={"carol": {"permission": "write", "role_name": "write"}},
            )
        )
        passed, msg, _, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_B)
        self.assertFalse(passed)
        self.assertIn("commits anteriores", msg)

    def test_human_pr_dismissed_approval_blocked(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_A, user=ALICE)
        gh = MockGitHubCLI(
            routes=self._base_routes(
                pr=pr,
                commits=[make_commit(SHA_A, ALICE)],
                reviews=[make_review(1, CAROL, "DISMISSED", SHA_A, "2026-12-27T10:00:00Z")],
                perms={"carol": {"permission": "write", "role_name": "write"}},
            )
        )
        passed, msg, _, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_A, event_name="pull_request_review", event_action="dismissed")
        self.assertFalse(passed)
        self.assertIn("descartadas o revocadas", msg)

    def test_human_pr_approval_revoked_by_changes_requested_blocked(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_A, user=ALICE)
        gh = MockGitHubCLI(
            routes=self._base_routes(
                pr=pr,
                commits=[make_commit(SHA_A, ALICE)],
                reviews=[
                    make_review(1, CAROL, "APPROVED", SHA_A, "2026-12-27T10:00:00Z"),
                    make_review(2, CAROL, "CHANGES_REQUESTED", SHA_A, "2026-12-27T10:05:00Z"),
                ],
                perms={"carol": {"permission": "write", "role_name": "write"}},
            )
        )
        passed, msg, _, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_A)
        self.assertFalse(passed)
        self.assertIn("descartadas o revocadas", msg)

    def test_human_pr_approval_followed_by_comment_remains_valid(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_A, user=ALICE)
        gh = MockGitHubCLI(
            routes=self._base_routes(
                pr=pr,
                commits=[make_commit(SHA_A, ALICE)],
                reviews=[
                    make_review(1, CAROL, "CHANGES_REQUESTED", SHA_B, "2026-12-27T09:50:00Z"),
                    make_review(2, CAROL, "APPROVED", SHA_A, "2026-12-27T10:00:00Z"),
                    make_review(3, CAROL, "COMMENTED", SHA_A, "2026-12-27T10:05:00Z"),
                ],
                perms={"carol": {"permission": "admin", "role_name": "admin"}},
            )
        )
        passed, msg, _, _ = run_eval(gh, pr_number=10, event_head_sha=SHA_A)
        self.assertTrue(passed, msg)
        self.assertIn("@carol", msg)


class AppPRProvenanceAndSoDTests(unittest.TestCase):
    def _app_routes(
        self,
        *,
        pr_number: int = 6,
        issue_number: int = 1,
        run_id: int = 51964079348,
        attempts: list[dict[str, Any]],
        head_sha: str = SHA_A,
        head_ref: str | None = None,
        pr_user: dict[str, Any] = APP_BOT,
        pr_body: str = "Lanzado-por: @someone-else",
        commits: list[dict[str, Any]] | None = None,
        reviews: list[dict[str, Any]] | None = None,
        perms: dict[str, dict[str, Any]] | None = None,
        head_repo_id: int = REPO_ID,
        workflow_path_def: str = WORKFLOW_SIGNER_PATH,
    ) -> dict[str, Any]:
        last_attempt = attempts[-1]["run_attempt"]
        branch = head_ref if head_ref is not None else f"agent/issue-{issue_number}-{run_id}-{last_attempt}"
        pr = make_pr(
            number=pr_number,
            head_sha=head_sha,
            head_ref=branch,
            user=pr_user,
            body=pr_body,
            head_repo_id=head_repo_id,
            commits_count=len(commits) if commits is not None else 1,
        )
        routes: dict[str, Any] = {
            f"repos/{REPO}": {"id": REPO_ID, "default_branch": DEFAULT_BRANCH},
            f"repos/{REPO}/pulls/{pr_number}": pr,
            f"repos/{REPO}/pulls/{pr_number}/commits?per_page=100": [
                commits if commits is not None else [make_commit(head_sha, pr_user)]
            ],
            f"repos/{REPO}/pulls/{pr_number}/reviews?per_page=100": [reviews or []],
            f"repos/{REPO}/actions/runs/{run_id}": attempts[-1],
            f"repos/{REPO}/actions/workflows/464110420": {"id": 464110420, "path": workflow_path_def},
        }
        for att in attempts:
            routes[f"repos/{REPO}/actions/runs/{run_id}/attempts/{att['run_attempt']}"] = att
        for login, perm_obj in (perms or {}).items():
            routes[f"repos/{REPO}/collaborators/{login}/permission"] = perm_obj
        return routes

    def test_app_pr_verified_and_approved_by_independent_human_passes(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        gh = MockGitHubCLI(
            routes=self._app_routes(
                attempts=[att1],
                reviews=[make_review(1, CAROL, "APPROVED", SHA_A, "2026-12-27T10:00:00Z")],
                perms={"carol": {"permission": "write", "role_name": "write"}},
            ),
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], "")],
        )
        passed, msg, prov, _ = run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertTrue(passed, msg)
        self.assertEqual(prov.pr_kind, "app")
        self.assertIn("App verificada", msg)
        self.assertIn("@carol", msg)

    def test_app_pr_ignores_edited_lanzado_por_and_blocks_original_actor(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        gh = MockGitHubCLI(
            routes=self._app_routes(
                attempts=[att1],
                pr_body="Lanzado-por: @dave\n",  # spoofed editable line!
                reviews=[make_review(1, ALICE, "APPROVED", SHA_A, "2026-12-27T10:00:00Z")],
                perms={"alice": {"permission": "admin", "role_name": "admin"}},
            ),
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], "")],
        )
        passed, msg, _, _ = run_eval(gh, pr_number=6, event_head_sha=SHA_A, event_action="edited")
        self.assertFalse(passed)
        self.assertIn("@alice", msg)
        self.assertIn("solicitante", msg)

    def test_app_pr_blocks_all_rerunners_including_intermediate_attempts(self) -> None:
        att1 = make_run_attempt(
            run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE, conclusion="failure"
        )
        att2 = make_run_attempt(
            run_id=51964079348, attempt=2, actor=ALICE, triggering_actor=BOB, conclusion="failure"
        )
        att3 = make_run_attempt(
            run_id=51964079348, attempt=3, actor=ALICE, triggering_actor=CAROL, conclusion="success"
        )
        verified_att = make_verified_attestation(pr_number=6, head_sha=SHA_A, run_attempt=3)

        # Intermediate re-runner BOB (attempt 2) AND final re-runner CAROL (attempt 3) must both be blocked.
        gh_blocked = MockGitHubCLI(
            routes=self._app_routes(
                attempts=[att1, att2, att3],
                reviews=[
                    make_review(1, ALICE, "APPROVED", SHA_A, "2026-12-27T10:00:00Z"),
                    make_review(2, BOB, "APPROVED", SHA_A, "2026-12-27T10:01:00Z"),
                    make_review(3, CAROL, "APPROVED", SHA_A, "2026-12-27T10:02:00Z"),
                ],
                perms={
                    "alice": {"permission": "admin", "role_name": "admin"},
                    "bob": {"permission": "admin", "role_name": "admin"},
                    "carol": {"permission": "admin", "role_name": "admin"},
                },
            ),
            attestation_responses=[(True, [verified_att], "")],
        )
        passed, msg, _, _ = run_eval(gh_blocked, pr_number=6, event_head_sha=SHA_A)
        self.assertFalse(passed)
        self.assertIn("@alice", msg)
        self.assertIn("@bob", msg)
        self.assertIn("@carol", msg)
        self.assertIn("relanzador", msg)

        # Independent DAVE passes.
        gh_pass = MockGitHubCLI(
            routes=self._app_routes(
                attempts=[att1, att2, att3],
                reviews=[
                    make_review(1, BOB, "APPROVED", SHA_A, "2026-12-27T10:01:00Z"),
                    make_review(2, DAVE, "APPROVED", SHA_A, "2026-12-27T10:05:00Z"),
                ],
                perms={
                    "bob": {"permission": "admin", "role_name": "admin"},
                    "dave": {"permission": "write", "role_name": "write"},
                },
            ),
            attestation_responses=[(True, [verified_att], "")],
        )
        passed, msg, _, _ = run_eval(gh_pass, pr_number=6, event_head_sha=SHA_A)
        self.assertTrue(passed, msg)
        self.assertIn("@dave", msg)

    def test_app_pr_blocks_renamed_original_actor_by_immutable_user_id(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        alice_renamed = {"id": ALICE["id"], "login": "alice-renamed", "type": "User"}
        gh = MockGitHubCLI(
            routes=self._app_routes(
                attempts=[att1],
                reviews=[make_review(1, alice_renamed, "APPROVED", SHA_A, "2026-12-27T10:00:00Z")],
                perms={"alice-renamed": {"permission": "admin", "role_name": "admin"}},
            ),
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], "")],
        )
        passed, msg, _, _ = run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertFalse(passed)
        self.assertIn("@alice-renamed", msg)
        self.assertIn("solicitante", msg)

    def test_app_pr_missing_attestation_blocks_provenance(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        gh = MockGitHubCLI(
            routes=self._app_routes(
                attempts=[att1],
                reviews=[make_review(1, CAROL, "APPROVED", SHA_A, "2026-12-27T10:00:00Z")],
                perms={"carol": {"permission": "admin", "role_name": "admin"}},
            ),
            attestation_responses=[(False, [], "HTTP 404: Not Found")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertIn("No se pudo verificar la attestation firmada", str(ctx.exception))

    def test_app_pr_predicate_run_mismatch_vs_oidc_certificate_blocks(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        tampered = make_verified_attestation(
            pr_number=6,
            head_sha=SHA_A,
            run_id=999999999,
            cert_run_id=51964079348,
        )
        gh = MockGitHubCLI(
            routes=self._app_routes(attempts=[att1]),
            attestation_responses=[(True, [tampered], "")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertIn("no coincide con el certificado OIDC", str(ctx.exception))

    def test_app_pr_self_hosted_or_wrong_ref_attestation_blocks(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        bad_att = make_verified_attestation(
            pr_number=6, head_sha=SHA_A, signer_ref="refs/heads/feat/evil"
        )
        gh = MockGitHubCLI(
            routes=self._app_routes(attempts=[att1]),
            attestation_responses=[(True, [bad_att], "")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertIn("Attestation firmada rechazada", str(ctx.exception))

    def test_app_pr_branch_mismatch_blocks(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        gh = MockGitHubCLI(
            routes=self._app_routes(attempts=[att1], head_ref="agent/issue-999-51964079348-1"),
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], "")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertIn("no coincide con la rama atestada", str(ctx.exception))

    def test_app_pr_fork_repo_blocks(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        gh = MockGitHubCLI(
            routes=self._app_routes(attempts=[att1], head_repo_id=999999),
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], "")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertIn("repositorio externo o fork", str(ctx.exception))

    def test_app_pr_unauthorized_bot_when_slug_configured_blocks(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        gh = MockGitHubCLI(
            routes=self._app_routes(attempts=[att1], pr_user=OTHER_BOT),
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], "")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A, agent_app_slug="antoniolg-factory-agent")
        self.assertIn("bot no autorizado", str(ctx.exception))

    def test_app_pr_head_commit_not_authored_by_bot_blocks(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        gh = MockGitHubCLI(
            routes=self._app_routes(attempts=[att1], commits=[make_commit(SHA_A, BOB)]),
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], "")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertIn("no fue creado por la GitHub App", str(ctx.exception))

    def test_app_pr_non_human_workflow_actor_blocks(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=OTHER_BOT, triggering_actor=OTHER_BOT)
        gh = MockGitHubCLI(
            routes=self._app_routes(attempts=[att1]),
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], "")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertIn("procedencia humana", str(ctx.exception))

    def test_app_pr_missing_intermediate_attempt_in_api_fails_closed(self) -> None:
        att1 = make_run_attempt(
            run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE, conclusion="failure"
        )
        att2 = make_run_attempt(
            run_id=51964079348, attempt=2, actor=ALICE, triggering_actor=BOB, conclusion="success"
        )
        routes = self._app_routes(attempts=[att1, att2])
        del routes[f"repos/{REPO}/actions/runs/51964079348/attempts/1"]
        gh = MockGitHubCLI(
            routes=routes,
            attestation_responses=[(True, [make_verified_attestation(pr_number=6, head_sha=SHA_A, run_attempt=2)], "")],
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=6, event_head_sha=SHA_A)
        self.assertIn("attempts/1", str(ctx.exception))

    def test_app_pr_in_progress_run_during_opened_and_attestation_retry_succeeds(self) -> None:
        att1 = make_run_attempt(
            run_id=51964079348,
            attempt=1,
            actor=ALICE,
            triggering_actor=ALICE,
            status="in_progress",
            conclusion=None,
        )
        gh = MockGitHubCLI(
            routes=self._app_routes(attempts=[att1], reviews=[]),
            attestation_responses=[
                (False, [], "HTTP 404: Not Found"),
                (True, [make_verified_attestation(pr_number=6, head_sha=SHA_A)], ""),
            ],
        )
        passed, msg, prov, _ = run_eval(
            gh,
            pr_number=6,
            event_head_sha=SHA_A,
            event_name="pull_request",
            event_action="opened",
            retry_attempts=3,
            retry_delay_seconds=0.0,
        )
        self.assertEqual(gh.attestation_calls, 2)
        self.assertIsNotNone(prov)
        self.assertEqual(prov.pr_kind, "app")
        # Provenance verified cleanly, blocked solely because no approval exists yet.
        self.assertFalse(passed)
        self.assertIn("falta al menos una aprobación vigente", msg)

    def test_stale_event_head_sha_blocks(self) -> None:
        pr = make_pr(number=10, head_sha=SHA_B, user=ALICE)
        gh = MockGitHubCLI(
            routes={
                f"repos/{REPO}": {"id": REPO_ID, "default_branch": DEFAULT_BRANCH},
                f"repos/{REPO}/pulls/10": pr,
            }
        )
        with self.assertRaises(SOD.SoDBlockError) as ctx:
            run_eval(gh, pr_number=10, event_head_sha=SHA_A)
        self.assertIn("ya fue sustituido", str(ctx.exception))


class EndToEndCLIExecutionTests(unittest.TestCase):
    """Execute the exact embedded workflow script as a subprocess with a fake gh CLI."""

    def _run_embedded_script(
        self,
        *,
        fixture: dict[str, Any],
        extra_env: dict[str, str],
    ) -> tuple[subprocess.CompletedProcess[str], list[dict[str, Any]], str]:
        wf_source = extract_embedded_python(WORKFLOW_PATH.read_text(encoding="utf-8"))

        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            script_path = tmp / "sod_check.py"
            script_path.write_text(wf_source, encoding="utf-8")

            fixture_path = tmp / "fixture.json"
            fixture_path.write_text(json.dumps(fixture), encoding="utf-8")

            status_log_path = tmp / "statuses.jsonl"
            summary_path = tmp / "summary.md"

            fake_gh = tmp / "gh"
            fake_gh.write_text(
                textwrap.dedent(
                    f"""\
                    #!{sys.executable}
                    import json
                    import os
                    import sys

                    fixture = json.load(open(os.environ["FAKE_GH_FIXTURE"], encoding="utf-8"))
                    args = sys.argv[1:]

                    if args[:2] == ["attestation", "verify"]:
                        att = fixture.get("attestation")
                        if att is None:
                            sys.stderr.write("HTTP 404: Not Found\\n")
                            sys.exit(1)
                        sys.stdout.write(json.dumps(att))
                        sys.exit(0)

                    if args[:1] == ["api"]:
                        method = "GET"
                        input_file = None
                        endpoint = None
                        i = 1
                        while i < len(args):
                            if args[i] == "--method":
                                method = args[i + 1]
                                i += 2
                            elif args[i] == "--input":
                                input_file = args[i + 1]
                                i += 2
                            elif args[i] in ("--paginate", "--slurp"):
                                i += 1
                            else:
                                endpoint = args[i]
                                i += 1
                        if method == "POST" and endpoint and "/statuses/" in endpoint:
                            body = json.load(open(input_file, encoding="utf-8"))
                            with open(os.environ["FAKE_GH_STATUS_LOG"], "a", encoding="utf-8") as fh:
                                fh.write(json.dumps({{"endpoint": endpoint, "body": body}}) + "\\n")
                            sys.stdout.write(json.dumps({{"id": 1, **body}}))
                            sys.exit(0)
                        routes = fixture.get("routes", {{}})
                        if endpoint not in routes:
                            sys.stderr.write(f"gh: Not Found (HTTP 404) for {{endpoint}}\\n")
                            sys.exit(1)
                        sys.stdout.write(json.dumps(routes[endpoint]))
                        sys.exit(0)

                    sys.stderr.write(f"Unexpected gh args: {{args!r}}\\n")
                    sys.exit(2)
                    """
                ),
                encoding="utf-8",
            )
            fake_gh.chmod(fake_gh.stat().st_mode | stat.S_IXUSR)

            env = {
                "PATH": f"{tmp}:{os.environ.get('PATH', '')}",
                "GH_TOKEN": "fake-github-token",
                "GITHUB_SERVER_URL": SERVER_URL,
                "GITHUB_STEP_SUMMARY": str(summary_path),
                "REPOSITORY": REPO,
                "REPOSITORY_ID": str(REPO_ID),
                "EVENT_NAME": "pull_request_review",
                "EVENT_ACTION": "submitted",
                "WORKFLOW_RUN_ID": "777",
                "WORKFLOW_RUN_ATTEMPT": "2",
                "AGENT_APP_SLUG": "",
                "STATUS_CONTEXT": "sod-check",
                "EXPECTED_SIGNER_WORKFLOW_PATH": WORKFLOW_SIGNER_PATH,
                "EXPECTED_PREDICATE_TYPE": PREDICATE_TYPE,
                "EXPECTED_OIDC_ISSUER": OIDC_ISSUER,
                "ATTESTATION_RETRY_ATTEMPTS": "1",
                "ATTESTATION_RETRY_DELAY_SECONDS": "0",
                "FAKE_GH_FIXTURE": str(fixture_path),
                "FAKE_GH_STATUS_LOG": str(status_log_path),
                **extra_env,
            }

            res = subprocess.run(
                [sys.executable, "-I", str(script_path)],
                env=env,
                capture_output=True,
                text=True,
                check=False,
            )

            statuses = []
            if status_log_path.exists():
                for line in status_log_path.read_text(encoding="utf-8").splitlines():
                    if line.strip():
                        statuses.append(json.loads(line))
            summary = summary_path.read_text(encoding="utf-8") if summary_path.exists() else ""
            return res, statuses, summary

    def test_e2e_app_pr_success_publishes_sod_check_status_and_summary(self) -> None:
        att1 = make_run_attempt(run_id=51964079348, attempt=1, actor=ALICE, triggering_actor=ALICE)
        fixture = {
            "attestation": [make_verified_attestation(pr_number=6, head_sha=SHA_A)],
            "routes": {
                f"repos/{REPO}": {"id": REPO_ID, "default_branch": DEFAULT_BRANCH},
                f"repos/{REPO}/pulls/6": make_pr(
                    number=6,
                    head_sha=SHA_A,
                    head_ref="agent/issue-1-51964079348-1",
                    user=APP_BOT,
                    body="Lanzado-por: @fake",
                ),
                f"repos/{REPO}/pulls/6/commits?per_page=100": [[make_commit(SHA_A, APP_BOT)]],
                f"repos/{REPO}/pulls/6/reviews?per_page=100": [
                    [make_review(1, CAROL, "APPROVED", SHA_A, "2026-12-27T11:00:00Z")]
                ],
                f"repos/{REPO}/actions/runs/51964079348": att1,
                f"repos/{REPO}/actions/runs/51964079348/attempts/1": att1,
                f"repos/{REPO}/actions/workflows/464110420": {
                    "id": 464110420,
                    "path": WORKFLOW_SIGNER_PATH,
                },
                f"repos/{REPO}/collaborators/carol/permission": {
                    "permission": "write",
                    "role_name": "maintain",
                },
            },
        }

        res, statuses, summary = self._run_embedded_script(
            fixture=fixture,
            extra_env={"PR_NUMBER": "6", "EVENT_HEAD_SHA": SHA_A},
        )
        self.assertEqual(res.returncode, 0, f"stderr={res.stderr}\nstdout={res.stdout}")
        self.assertEqual(len(statuses), 1)
        st = statuses[0]
        self.assertEqual(st["endpoint"], f"repos/{REPO}/statuses/{SHA_A}")
        self.assertEqual(st["body"]["context"], "sod-check")
        self.assertEqual(st["body"]["state"], "success")
        self.assertLessEqual(len(st["body"]["description"]), 140)
        self.assertEqual(
            st["body"]["target_url"],
            f"{SERVER_URL}/{REPO}/actions/runs/777/attempts/2",
        )
        self.assertIn("PASS (`success`)", summary)
        self.assertIn("`@carol`", summary)

    def test_e2e_blocked_publishes_failure_status_capped_at_140_chars(self) -> None:
        fixture = {
            "attestation": None,
            "routes": {
                f"repos/{REPO}": {"id": REPO_ID, "default_branch": DEFAULT_BRANCH},
                f"repos/{REPO}/pulls/6": make_pr(
                    number=6,
                    head_sha=SHA_A,
                    head_ref="agent/issue-1-51964079348-1",
                    user=APP_BOT,
                ),
                f"repos/{REPO}/pulls/6/commits?per_page=100": [[make_commit(SHA_A, APP_BOT)]],
            },
        }
        res, statuses, summary = self._run_embedded_script(
            fixture=fixture,
            extra_env={"PR_NUMBER": "6", "EVENT_HEAD_SHA": SHA_A},
        )
        self.assertEqual(res.returncode, 1)
        self.assertEqual(len(statuses), 1)
        st = statuses[0]
        self.assertEqual(st["endpoint"], f"repos/{REPO}/statuses/{SHA_A}")
        self.assertEqual(st["body"]["context"], "sod-check")
        self.assertEqual(st["body"]["state"], "failure")
        self.assertLessEqual(len(st["body"]["description"]), 140)
        self.assertIn("attestation", st["body"]["description"].lower())
        self.assertIn("BLOCKED (`failure`)", summary)


if __name__ == "__main__":
    unittest.main()
