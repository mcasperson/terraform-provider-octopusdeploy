# Running integration tests

At this moment you can run tests in two ways:
- Using Octopus Deploy container created within test session
- Using separately running instance of Octopus Deploy (BYO)

> [!WARNING]
> We have tests which directly access automatically created Octopus Deploy Docker container and executes 'terraform' command directly.  
> For such tests make sure that `terraform` command is recognisable.  
> We are planning to remove these and replace with tests which rely on terraform built-in testing framework

## Separately running Octopus Deploy instance (BYO)

Run instance of Octopus Deploy before executing tests.

Make sure next environment variables are available:
```
TF_ACC_LOCAL=1
OCTOPUS_URL='http://localhost:<port-number>'
OCTOPUS_APIKEY='<api-key>'
```

### From terminal
Execute from repository's root directory
```
go test -run "^(?:TestAccOctopusDeployNuGetFeedBasic|TestAccResourceBuiltInTrigger)$" -timeout 0 ./...
```

## Automatically created Octopus Deploy instance

Instance of Octopus Deploy and it's dependencies will be created and run automatically as part of the test session.  

Make sure next environment variables are available:

```
LICENSE=<octopus-deploy-server-license-base-64-string>
OCTOTESTIMAGEURL='docker.packages.octopushq.com/octopusdeploy/octopusdeploy'
OCTOTESTVERSION='latest'
OCTODISABLEOCTOCONTAINERLOGGING='true'
OCTOTESTSKIPINIT='true'
OCTOTESTRETRYCOUNT=1
GOMAXPROCS=1
```

### From terminal
Execute from repository's root directory with additional parameter `-createSharedContainer=true`
```
go test -run "^(?:TestAccResourceBuiltInTrigger)$" -timeout 0 ./... -createSharedContainer=true
```

## Parallel tests
The tests run in parallel, one per CPU core by default. Most of the time goes to the CPU, so a higher `-parallel` doesn't help. Use `-parallel 1` to run them one at a time.

How to write a new test:

| The test | Start it with |
|---|---|
| Only touches what it creates, with random names or in a space from `NewTestSpace` | `t.Parallel()` |
| Writes something that exists once on the server, such as the SMTP configuration | `parallelExclusive(t, "smtp_configuration")`. It waits for the other tests that name the same setting |
| Changes how the server treats all other tests, such as maintenance mode, a feature toggle or the license, or calls `t.Setenv` | Nothing. It runs alone, before the parallel tests |

A test that counts everything of a kind, such as all workers, needs its own space.

To change a deployment target behind Terraform's back, use `editDeploymentTarget`. Octopus checks the health of every new target in the background, and saving the result overwrites an edit made at the same moment.

The tests run in a shuffled order that is the same each time. Use `-shuffle off` for the order of the source.

The test run turns off the telemetry of the server, and restores it at the end when you brought your own server. Without internet access, Octopus otherwise takes more than 30 seconds to answer each request that sends telemetry, such as the creation of an approval rule.

## Testing Environment
Test may require elevated privileges to create symlinks for schema directories

### Optional environment variables
Some tests require next environment variables    
AWS related:
```
ECR_ACCESS_KEY
ECR_SECRET_KEY
```
GitHub related:
```
GIT_USERNAME
GIT_CREDENTIAL
```

### Tests that need external services
Some tests need a service that is not always available. They are skipped without it, and the reason names the service:

| Service | Needed for | Available when |
|---|---|---|
| `registry` | Upgrade tests that download an older release of the provider | `registry.terraform.io` answers |
| `community-library` | Community step template tests | The Octopus server has downloaded the library |
| `git` | Version controlled projects and channel rules | `GIT_URL`, `GIT_USERNAME`, and `GIT_PASSWORD` or `GIT_CREDENTIAL` are set. The Git resource rules test also needs the `GIT_RESOURCE_RULE_*` variables |
| `github` | The default branch test of version controlled projects | As `git`, with a `GIT_URL` on github.com |
| `github-app` | GitHub connections | The `OCTOPUS_TEST_GITHUB_*` variables are set, and `OCTOPUS_PLATFORM_HUB_GITHUB_CONNECTION_ID` for the Platform Hub settings |
| `gitlab` | GitLab connections | `OCTOPUS_TEST_GITLAB_TOKEN` is set |

Set `TEST_REQUIRED_SERVICES` where a service must be present, such as in CI. Tests then fail without it instead of being skipped. It holds service names separated by commas, or `all`:
```
TEST_REQUIRED_SERVICES='registry,community-library'
```
To provide the `git` service, start a disposable Git server and export the variables it prints:
```
export $(ci-scripts/start-git-server.sh)
```
Remove it with `docker rm -f octopus-test-git`.

With `registry` in the list, the tests run without checking `registry.terraform.io`, so Terraform can use a provider mirror.

Upgrade tests ignore `dev_overrides` in the Terraform CLI configuration, because Terraform would then run your build instead of the old release.

A new test calls `RequireRegistry` or `SkipWithout` from `internal/test`.

### Configure IDE (GoLand)
GoLand creates new run configuration for every new test.  
To be able to run different tests without manually adding environment variables to new configuration, we can set them once in "Go Test" configuration template.   
`Edit Configurations...` >> `Edit configuration templates...` >> `Go Test`

- Add environment variables
- Enable `Run with elevated privileges` (_IDE creating symlinks for schema directories_)

Now you will be able to run or debug tests

