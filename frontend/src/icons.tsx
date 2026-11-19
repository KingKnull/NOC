import type { SVGProps } from "react";

const paths: Record<string, string> = {
  menu: "M3 6h18M3 12h18M3 18h18",
  panel: "M3 3h18v18H3zM9 3v18M5 8h2M5 12h2",
  wallboard: "M2 3h20v14H2zM8 21h8M12 17v4M5 7h5v6H5zM13 7h6M13 11h6",
  directory: "M3 3h7v7H3zM14 4h7M14 8h7M3 14h7v7H3zM14 15h7M14 19h7",
  dashboard: "M3 3h18v18H3zM7 16V9M12 16V6M17 16v-4",
  template: "M4 3h16v18H4zM7 7h10M7 11h4M7 15h10",
  classify: "M3 4h18M3 12h12M3 20h6M17 8l4 4-4 4",
  report: "M5 2h10l4 4v16H5zM15 2v5h4M8 11h8M8 15h8M8 19h5",
  quarantine: "M4 4h16v16H4zM8 8l8 8M16 8l-8 8",
  audit: "M8 3h12v18H4V7M8 3v4H4M8 11h8M8 15h8M8 19h4",
  archive: "M3 3h18v5H3zM5 8v13h14V8M9 12h6",
  lifecycle: "M12 3a9 9 0 1 0 9 9M12 1v5M21 3v5h-5M8 12l3 3 5-6",
  discover: "M10 3a7 7 0 1 0 0 14 7 7 0 0 0 0-14ZM15 15l6 6M10 6v8M6 10h8",
  route: "M4 4h5v5H4zM15 15h5v5h-5zM9 6h8v9M6 9v8h9",
  help: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18ZM9 9a3 3 0 0 1 6 0c0 2-3 2-3 4M12 17v.1",
  grid: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
  pulse: "M2 12h4l3-8 5 16 3-8h5",
  bell: "M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4",
  incident: "M12 3 2 21h20L12 3ZM12 9v5M12 17v.1",
  server: "M3 3h18v7H3zM3 14h18v7H3zM7 6.5h.1M7 17.5h.1M11 6.5h6M11 17.5h6",
  network: "M8 2h8v6H8zM2 16h8v6H2zM14 16h8v6h-8zM12 8v4M6 16v-4h12v4",
  calendar: "M4 5h16v16H4zM4 10h16M8 2v6M16 2v6M8 14h3M8 17h6",
  handover: "M3 7h14l-4-4M17 7l-4 4M21 17H7l4-4M7 17l4 4",
  book: "M3 3h7l2 2 2-2h7v16h-7l-2 2-2-2H3zM12 5v16",
  shield: "M12 2 3 6v6c0 5 9 10 9 10s9-5 9-10V6l-9-4ZM8 12l3 3 5-6",
  settings:
    "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM9 2h6l1 4 4 1 2 5-3 3v4l-5 3-3-3-4 1-4-4 1-4-3-3 3-5 4 1 1-4Z",
  search: "M10.5 3a7.5 7.5 0 1 0 0 15 7.5 7.5 0 0 0 0-15ZM16 16l5 5",
  plus: "M12 4v16M4 12h16",
  minus: "M5 12h14",
  close: "M5 5l14 14M19 5 5 19",
  chevron: "M9 5l7 7-7 7",
  down: "M6 9l6 6 6-6",
  arrow: "M4 12h16M14 6l6 6-6 6",
  check: "M4 12l5 5L20 6",
  clock: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18ZM12 7v5l3 2",
  refresh: "M20 11a8 8 0 1 0-2 7M20 4v7h-7",
  logout: "M9 3H3v18h6M9 12h12M16 7l5 5-5 5",
  link: "M9 15l6-6M8 12l-3 3a4 4 0 0 0 6 6l3-3M10 6l3-3a4 4 0 0 1 6 6l-3 3",
  lock: "M5 11h14v10H5zM8 11V7a4 4 0 0 1 8 0v4M12 15v3",
  terminal: "M3 4h18v16H3zM6 8l4 4-4 4M13 16h5",
  copy: "M8 8h13v13H8zM3 16V3h13",
  keyboard: "M2 6h20v12H2zM6 10h.1M10 10h.1M14 10h.1M18 10h.1M8 14h8",
  sun: "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4",
  moon: "M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8Z",
  sliders: "M4 6h16M4 12h16M4 18h16M8 4v4M16 10v4M10 16v4",
  layers: "M12 3 2 8l10 5 10-5-10-5ZM2 13l10 5 10-5M2 17l10 5 10-5",
};

const rtlMirrored = new Set(["chevron", "arrow", "logout"]);

export function Icon({
  name,
  ...props
}: SVGProps<SVGSVGElement> & { name: string }) {
  return (
    <svg
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.65"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      data-rtl-mirror={rtlMirrored.has(name) ? "true" : undefined}
      {...props}
    >
      <path d={paths[name] || paths.help} />
    </svg>
  );
}
