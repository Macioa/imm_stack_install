/**
 * The sample's people and accounts, and the seeds.exs that creates them through the app's own code.
 *
 * Accounts: Acme > Acme East > Acme East Support, and Globex on its own.
 *
 * @module test/lib/seeds
 * @example
 * ```js
 * import { PEOPLE, PASSWORD, seedsFile } from "./seeds.mjs";
 * writeFileSync(file, seedsFile());
 * ```
 */
import { REPORT_TAG } from "./entities.mjs";

const PASSWORD = "e2e sample password 1";

/** Started before the seeds, which run without the project's own servers */
const APPS = ["sample", "sample_auth_db", "sample_db", "pbkdf2_elixir", "ithibati"];

const PEOPLE = {
  appAdmin: "app.admin@example.com",
  secondAppAdmin: "second.app.admin@example.com",
  accountAdmin: "account.admin@example.com",
  secondAccountAdmin: "second.account.admin@example.com",
  member: "member@example.com",
  outsider: "outsider@example.com",
};

/**
 * The first sign-up becomes an app admin, the way a new project starts; the second is granted it.
 * With payments, adding a member reads the plan, so apps names the billing database to start.
 */
const seedsFile = ({
  apps = [],
} = {}) => `# Sample data for the end-to-end test: mix run --no-start <this file>
import Ecto.Query

Enum.each([${[...APPS, ...apps].map((name) => `:${name}`).join(", ")}], fn app -> {:ok, _} = Application.ensure_all_started(app) end)

alias AuthWeb.Accounts
alias AuthWeb.Accounts.{AccessTag, Offers, User}
alias Sample.{AnnouncementContext, AuthRepo, InvoiceContext, Repo, ReportContext}

register = fn email ->
  {:ok, user} = Accounts.register_user(%{"email" => email, "password" => "${PASSWORD}"})
  user
end

# Users
app_admin = register.("${PEOPLE.appAdmin}")
second_app_admin = register.("${PEOPLE.secondAppAdmin}")
account_admin = register.("${PEOPLE.accountAdmin}")
second_account_admin = register.("${PEOPLE.secondAccountAdmin}")
member = register.("${PEOPLE.member}")
outsider = register.("${PEOPLE.outsider}")

now = DateTime.utc_now(:second)
AuthRepo.update_all(from(u in User), set: [confirmed_at: now])

# App admins
{:ok, _} = Accounts.grant_access(second_app_admin, "admin", granted_by: app_admin)

# Accounts and subaccounts
{:ok, acme} = Accounts.create_account(account_admin, %{name: "Acme"})
{:ok, east} = Accounts.create_account(account_admin, %{name: "Acme East", parent_account_id: acme.id})
{:ok, _support} = Accounts.create_account(account_admin, %{name: "Acme East Support", parent_account_id: east.id})
{:ok, globex} = Accounts.create_account(outsider, %{name: "Globex"})

# Account admins: whoever creates an account is one, and they can make another
{:ok, _} = Accounts.add_account_member(acme, second_account_admin, by: account_admin, reason: "Joined the team")
{:ok, _} = Offers.make_admin(acme, second_account_admin)
{:ok, _} = Accounts.add_account_member(acme, member, by: account_admin, reason: "Joined the team")

# The access tag the report entity needs
%AccessTag{}
|> AccessTag.changeset(%{name: "${REPORT_TAG}", desc: "Read and write reports"})
|> AuthRepo.insert!(on_conflict: :nothing)

{:ok, _} = Accounts.grant_access(member, "${REPORT_TAG}", granted_by: app_admin)

# Rows for each kind of entity
{:ok, _} = AnnouncementContext.create_announcement(%{"title" => "Welcome", "body" => "Seeded, anyone can read this"})
{:ok, _} = ReportContext.create_report(%{"title" => "Yearly report", "body" => "Seeded, needs the reports tag"})

Enum.each(
  [{acme, "Acme customer", 100}, {east, "Acme East customer", 200}, {globex, "Globex customer", 300}],
  fn {account, customer, amount} ->
    Repo.put_account_id(account.id)
    {:ok, _} = InvoiceContext.create_invoice(%{"customer" => customer, "amount" => amount})
  end
)

IO.puts("Seeded #{AuthRepo.aggregate(User, :count)} users")
`;

export { PASSWORD, PEOPLE, seedsFile };
