import { dateLabel } from "./api";
import { sentinelLogIssueLabels, type SentinelLogHealth } from "./sentinelEvidence";

export function SentinelLogInputs({ health }: { health: SentinelLogHealth }) {
  const observations = health.input_status?.inputs;
  return <section className="sentinel-log-inputs" aria-label="Reported log input observations">
    <h4>Log input observations</h4>
    {observations ? Object.keys(observations).length ? <ul>{Object.entries(observations).sort(([a], [b]) => a.localeCompare(b)).map(([id, observation]) => <li key={id}>
      <strong>{id}</strong> · {observation.state === "pending" ? "Awaiting first poll" : observation.state === "available" ? "Poll completed" : "Attention reported"}
      {observation.observed_at && <p>Last poll: <time dateTime={observation.observed_at}>{dateLabel(observation.observed_at, true)}</time>.</p>}
      {!!observation.issues?.length && <ul>{observation.issues.map(code => <li key={code}>{sentinelLogIssueLabels[code]}</li>)}</ul>}
    </li>)}</ul> : <p>No inputs in this report.</p> : <>
      <p>Per-input observation details not reported. Legacy labels combine admission pressure and source errors; a completed poll is unverified.</p>
      {!!Object.keys(health.input_states).length && <ul>{Object.entries(health.input_states).sort(([a], [b]) => a.localeCompare(b)).map(([id, state]) => <li key={id}><strong>{id}</strong> · {state === "available" ? "Collection reported available; poll time unverified" : "Collection unavailable; reason unreported"}</li>)}</ul>}
    </>}
    <p>Polls are endpoint reports. Delivery receipts and historical source-gap accounting are separate evidence. A poll does not establish complete monitoring coverage.</p>
  </section>;
}
