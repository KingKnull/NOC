import type { Membership } from "./api";
import { canReadWorkspace } from "./navigation";

export function WorkspaceSelector({ value, members, onChange, command = false }: {
  value: string; members: Membership[]; onChange: (workspace: string) => void; command?: boolean;
}) {
  return <label className={command ? "command-workspace-selector" : "workspace-picker"}>
    <span className={command ? "sr-only" : undefined}>{command ? "Workspace" : "Operational workspace"}</span>
    <select aria-label="Operational workspace" value={value} onChange={e => onChange(e.target.value)}>
      {members.filter(canReadWorkspace).map(member => <option key={member.id} value={member.id}>{member.name}{member.state === "active" ? "" : ` · ${member.state}`}</option>)}
    </select>
  </label>;
}
