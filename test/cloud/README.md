# Cloud tests

Deploys one generated project, with its three APIs released `-public`, to local emulators of AWS, GCP and Azure and checks it there. It needs
no cloud account and no outside login.

This folder stands alone. It imports nothing from the stack: it builds this checkout's
`imm_stack_install` and runs its commands as programs, the way a user does. It is copied from ImmutableStack's
`test/cloud` and is not shipped.

## Run

You need Docker Desktop (running), Node 22 or later, Go, Elixir and the AWS CLI. The dependency bundle is
installed into `test/.work/bundle` when it is not there yet.

```sh
node run.mjs aws                 # one cloud, staging then prod
node run.mjs gcp --only staging  # one env
node run.mjs queue               # the queue moves that need no cloud
node run.mjs all                 # everything
```

Results are written to `output/<cloud>.md` and `.json`, logs to `output/logs`. The exit code is 1
when a check did not pass. A cloud takes 15 to 40 minutes.

## Emulators

`install/` holds a script for each, in `.sh` and `.ps1`. `run.mjs` calls them itself.

| Script                           | Emulator  | Port |
| -------------------------------- | --------- | ---- |
| `install/aws`                    | floci     | 4566 |
| `install/azure`                  | floci-az  | 4577 |
| `install/gcp`                    | floci-gcp | 4588 |
| `install/infisical.compose.yaml` | Infisical | 8799 |

```sh
sh install/aws.sh start     # or stop, status
```

Outside `run.mjs`, build the database images once first:
`docker build --target postgres -t imm_cloud_postgres:17 -f images/postgres.dockerfile images`, and
the same with `--target cloud_sql -t imm_cloud_sql:17` for GCP.

- The emulators start containers of their own, so they are given the Docker socket. They listen on
  this computer only.
- Nothing here deletes a container. To start afresh, remove it yourself:
  `docker rm -f imm_cloud_aws`.
- A run that is stopped halfway leaves its deployment. The next run clears it first. If Terraform
  says its state is locked, a `hashicorp/terraform` container is still finishing.

## What is checked

| Stage         | Checks                                                                                                                                                                                          |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| staging, prod | Apply to an empty account, push images, connect, migrate, serve every API to anyone, read and write the database, deliver through the cloud's queue, dead-letter a failure, plan again (AWS), remove everything |
| staging       | The app starts without Infisical, and prod's queue fits beside staging's                                                                                                                        |
| prod          | Terraform saves the database settings in Infisical, and the containers read them there                                                                                                          |
| queue         | One queue moves from the server to a stand-alone runner to the database by its config line alone                                                                                                |

The generated Terraform runs unedited. The emulators' addresses go in an override file beside it.
Not checked, because a release does not support it yet:

- `terraform destroy` on its own, on any cloud. The run clears what stops it first.
- Deploying in one go, applying again and an unchanged second plan on GCP and Azure. The run still
  takes those steps, printed as `STEP`, and puts right by hand what stops them.

`node ../local.mjs` runs the three clouds too. It sets `CLOUD_SAMPLES` to the commit it tests, which
gives that commit new samples in `.work/<commit>`. Without it the samples are made once and kept.

When a check fails, the run puts right by hand what the next one needs, so one fault does not hide
the others.

The app gets the settings Terraform passes it, read from Terraform's own plan. Only what the emulators
do differently is added: their addresses, a database port other than 5432, and the authority that
signed the database's certificate, which goes in the images' own list on AWS and Azure.

## What a pass does not prove

- **Permissions and networks.** The emulators accept nearly any IAM policy, security group and VPC. Who
  may call an API is read from the deployed settings. AWS's load balancer really forwards; its own
  certificate is the emulator's, for `cloud.test`.
- **Artifact Registry, Service Networking and global addresses on GCP.** floci-gcp has none, so
  `lib/gcp_stand_in.mjs` answers for them. Cloud SQL's user, address and certificate answers are adjusted there too. Who may
  call a service is recorded, never enforced.
- **Images on AWS.** floci accepts a Lambda function whose image does not exist. AWS does not.
- **Private DNS on Azure.** The database's name is written into each app's hosts file.
- **Starting from zero on Azure.** floci-az records a worker's scale rule and never follows it, so the
  worker keeps one copy running (`announce_worker_min_replicas = 1`).
- **Service Bus over TLS, and ordered queues.** The app reaches the emulator's broker without a
  certificate, and the sample's queue is unordered.

After `terraform init`, Terraform can reach nothing but the emulators. Docker does ask Google's real
registry once for the missing image of the project `floci-local`, and is refused.
