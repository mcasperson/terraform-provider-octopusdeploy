#!/bin/bash
# Starts a disposable Git server for the tests that need the "git" service, and prints the environment variables they read:
#
#   ci-scripts/start-git-server.sh >> "$GITHUB_ENV"
#   export $(ci-scripts/start-git-server.sh)
#
# Octopus runs in a container, so it reaches the server through an address of this machine. Set GIT_SERVER_HOST when the
# first address is not the right one. Remove the server with: docker rm -f octopus-test-git
set -euo pipefail

name=octopus-test-git
# Gitea 29.0.0
image=gitea/gitea@sha256:33bc0c980fc8e4b4760f14b4c0beeed6c0539127f8c14d7b1a474091b54b2605
port=${GIT_SERVER_PORT:-3080}
host=${GIT_SERVER_HOST:-$(hostname -I | awk '{print $1}')}
# The server holds nothing but the fixture below, so these are not secrets.
username=octopus-test
password=octopus-test-password
base_path=.octopus/git-resource-rules
action_slug=run-a-script
dependency_name=fixture

# Only the variables may go to standard output.
exec 3>&1 1>&2

docker run --detach --name "$name" --publish "$port:3000" \
  --env GITEA__security__INSTALL_LOCK=true \
  --env GITEA__database__DB_TYPE=sqlite3 \
  --env GITEA__service__DISABLE_REGISTRATION=true \
  --env GITEA__repository__ENABLE_PUSH_CREATE_USER=true \
  --env GITEA__repository__DEFAULT_PUSH_CREATE_PRIVATE=false \
  "$image"

ready=
for _ in $(seq 60); do
  if curl --silent --fail --max-time 2 --output /dev/null "http://localhost:$port/api/v1/version"; then
    ready=1
    break
  fi
  sleep 1
done
if [ -z "$ready" ]; then
  echo "The Git server did not start"
  docker logs "$name"
  exit 1
fi

docker exec --user git "$name" gitea admin user create \
  --username "$username" --password "$password" --email test@example.org --must-change-password=false

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/$base_path"

# The Git resource rules test needs a deployment process with a named Git dependency. The other tests write their own
# configuration to a new directory.
echo 'version = 10' > "$work/$base_path/schema_version.ocl"
touch "$work/$base_path/variables.ocl"
cat > "$work/$base_path/deployment_settings.ocl" <<'OCL'
connectivity_policy {
}

versioning_strategy {
    template = "#{Octopus.Version.LastMajor}.#{Octopus.Version.LastMinor}.#{Octopus.Version.NextPatch}"
}
OCL
cat > "$work/$base_path/deployment_process.ocl" <<OCL
step "$action_slug" {
    name = "Run a Script"

    action {
        action_type = "Octopus.Script"
        properties = {
            Octopus.Action.RunOnServer = "true"
            Octopus.Action.Script.ScriptBody = "echo hi"
            Octopus.Action.Script.ScriptSource = "Inline"
            Octopus.Action.Script.Syntax = "Bash"
        }

        git_dependencies "$dependency_name" {
            default_branch = "main"
            file_path_filters = []
            git_credential_type = "Anonymous"
            repository_uri = "http://$host:$port/$username/fixture.git"
        }
    }
}
OCL

git init --quiet --initial-branch=main "$work"
git -C "$work" add .
git -C "$work" -c user.name=test -c user.email=test@example.org commit --quiet --message "Add the fixture"
git -C "$work" push --quiet "http://$username:$password@localhost:$port/$username/fixture.git" main

cat >&3 <<VARIABLES
GIT_URL=http://$host:$port/$username/fixture.git
GIT_USERNAME=$username
GIT_PASSWORD=$password
GIT_RESOURCE_RULE_BASE_PATH=$base_path
GIT_RESOURCE_RULE_ACTION_SLUG=$action_slug
GIT_RESOURCE_RULE_DEPENDENCY_NAME=$dependency_name
VARIABLES
