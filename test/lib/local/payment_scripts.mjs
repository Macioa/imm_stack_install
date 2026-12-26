/**
 * Elixir scripts for the payment steps that have no page or route: refunds, cancels and webhooks.
 *
 * They call the sample's own billing code, which calls the provider with its test keys. Stripe
 * can't reach this computer, so the webhook script asks Stripe for the event it made, signs it the
 * way Stripe does and hands it to the running app.
 *
 * @module test/lib/local/payment_scripts
 * @example
 * ```js
 * import { PAYMENT_SCRIPTS } from "./payment_scripts.mjs";
 * const { stripe_refund } = PAYMENT_SCRIPTS;
 * ```
 */
/** The app loads the payment keys a moment after it starts */
const BILLING = `{:ok, _apps} = Application.ensure_all_started(:sample_billing)
alias BillingWeb.Payments

explain = fn
  %{__exception__: true} = error -> error |> Exception.message() |> String.replace("\\n", " ")
  reason -> inspect(reason)
end

keys_loaded? = fn _try ->
  Process.sleep(500)
  Enum.any?(["stripe", "paypal"], &match?({:ok, _keys}, MishkaPay.Credentials.fetch(&1, "e2e")))
end

true = Enum.any?(1..60, keys_loaded?)
`;

const PAYMENT = `${BILLING}
payment = Payments.get_payment(System.fetch_env!("PAYMENT_ID"))
`;

const REFUND = `${PAYMENT}
say.("status", case Payments.refund(payment) do
  {:ok, %{status: status}} -> status
  {:error, reason} -> explain.(reason)
end)
`;

const CANCEL = `${PAYMENT}
subscription = Sample.BillingRepo.get!(Payments.Subscription, payment.subscription_id)

say.("ends", case Payments.cancel_subscription(subscription) do
  {:ok, %{cancel_at_period_end: true}} -> "with its paid period"
  {:ok, %{status: status}} -> status
  {:error, reason} -> explain.(reason)
end)
`;

const WEBHOOK = `${PAYMENT}
tenant = payment.billing_account_id |> Payments.account_id() |> Payments.tenant()
keys = Payments.Keys.credentials("stripe", tenant)

our_event = fn _try ->
  Process.sleep(1000)

  Req.get!("https://api.stripe.com/v1/events",
    auth: {:bearer, keys.secret_key},
    params: [type: "checkout.session.completed", limit: 50]
  ).body["data"]
  |> Enum.find(&(&1["data"]["object"]["id"] == payment.checkout_id))
end

body = 1..20 |> Enum.find_value(our_event) |> Jason.encode!()
time = System.os_time(:second)

signature = fn secret ->
  mac = :crypto.mac(:hmac, :sha256, secret, "#{time}.#{body}") |> Base.encode16(case: :lower)
  "t=#{time},v1=#{mac}"
end

deliver = fn secret ->
  Req.post!("http://localhost:#{System.fetch_env!("BILLING_PORT")}/pay/webhooks/stripe/#{tenant}",
    body: body,
    headers: [{"content-type", "application/json"}, {"stripe-signature", signature.(secret)}],
    retry: false
  ).status
end

say.("forged", deliver.("whsec_not_the_real_secret"))
say.("after_forged", Payments.get_payment(payment.id).status)
say.("signed", deliver.(keys.webhook_secret))
`;

/** A real subscription needs a buyer's approval, so this one is made up: PayPal has to answer 404 */
const PAYPAL_CANCEL = `${BILLING}
say.("answer", case Payments.Gateway.cancel_subscription("paypal", "I-E2ENOTREAL00", "e2e") do
  {:error, %{status: status}} when is_integer(status) -> status
  {:error, reason} -> explain.(reason)
  {:ok, %{status: status}} -> status
end)
`;

const PAYMENT_SCRIPTS = {
  stripe_refund: REFUND,
  stripe_cancel: CANCEL,
  stripe_webhook: WEBHOOK,
  paypal_cancel: PAYPAL_CANCEL,
};

export { PAYMENT_SCRIPTS };
