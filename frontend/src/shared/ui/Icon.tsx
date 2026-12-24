const paths = {
  light:
    "M17 12a5 5 0 1 1-10 0 5 5 0 0 1 10 0ZM12 1v3m0 16v3M1 12h3m16 0h3M4 4l2 2m12 12 2 2M4 20l2-2M18 6l2-2",
  dark: "M21 14a9.5 9.5 0 0 1-11-11 9.4 9.4 0 1 0 11 11Z",
  system: "M4 3h16q2 0 2 2v10q0 2-2 2H4q-2 0-2-2V5q0-2 2-2ZM12 17v4m-5 0h10",
  inbox: "M2 13l4-9h12l4 9v6q0 1-2 1H4q-2 0-2-1ZM2 13h6l2 3h4l2-3h6",
  today: "M4 5h16q2 0 2 2v13q0 1-2 1H4q-2 0-2-1V7q0-2 2-2ZM7 2v5m10-5v5M2 10h20",
  kanban: "M3 4h18v12q0 3-3 3h-2q-2 0-2-3V4M3 4v14q0 3 3 3h2q2 0 2-3V4",
  planning: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M16.5 7.5l-3 6-6 3 3-6z",
  projects: "M2 8l10-6 10 6-10 6ZM2 12l10 6 10-6M2 16l10 6 10-6",
  reminders: "M5 10a7 7 0 0 1 14 0c0 4 1 5 2 7H3c1-2 2-3 2-7ZM10 20q2 4 4 0M12 3V1",
  learning:
    "M15 5a3 3 0 1 1-6 0 3 3 0 1 1 6 0ZM12 13Q8 10 3 11v8q5-1 9 2 4-3 9-2v-8q-5-1-9 2Zm0 0v8",
  habits: "M3 21h18M5 21v-7m5 7V10m5 11v-5m5 5V7M4 10l5-5 5 3 6-5",
  close: "M6 6l12 12M18 6 6 18",
  review: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM7.5 12l3 3 6-6",
  settings:
    "M10 2h4l.7 2.7 2 .9 2.6-1.1 2.1 3.6-2 2v3.8l2 2-2.1 3.6-2.6-1.1-2 .9L14 22h-4l-.7-2.7-2-.9-2.6 1.1-2.1-3.6 2-2v-3.8l-2-2 2.1-3.6 2.6 1.1 2-.9ZM16 12a4 4 0 1 1-8 0 4 4 0 1 1 8 0Z",
  guide: "M12 6Q8 2 2 5v15q6-3 10 1 4-4 10-1V5q-6-3-10 1Zm0 0v15",
  pencil: "m4 16 12-12q1-1 2 0l2 2q1 1 0 2L8 20l-5 1 1-5Zm10-10 4 4",
  mail: "M2 4h20v16H2ZM2 5l10 8L22 5",
  eye: "M2 12Q12 -3 22 12Q12 27 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0Z",
  eyeOff: "M3 3l18 18M9 5Q16 3 22 12l-3 4M6 7l-4 5Q8 21 16 19M9 9a4 4 0 0 0 6 6",
  lock: "M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3m-4 5v2",
  plus: "M4 12h16M12 4v16",
  folder: "M2 6q0-2 2-2h6l3 3h7q2 0 2 2v9q0 2-2 2H4q-2 0-2-2Z",
  more: "M3 12a1 1 0 1 0 2 0 1 1 0 1 0-2 0m8 0a1 1 0 1 0 2 0 1 1 0 1 0-2 0m8 0a1 1 0 1 0 2 0 1 1 0 1 0-2 0",
  logout: "M11 3H5q-2 0-2 2v14q0 2 2 2h6M9 12h13m-5-5 5 5-5 5",
  arrow: "M3 12h18m-7-7 7 7-7 7",
  trash: "M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7",
  archive: "M3 5h18v4H3zM5 9v11h14V9M10 13h4",
  unarchive: "M12 14V3M8 7l4-4 4 4M4 11h3m10 0h3M5 11v9h14v-9",
  next: "m9 5 7 7-7 7",
  external: "M14 3h7v7m0-7L10 14m0-9H4v15h15v-6",
  link: "M10 14a4.5 4.5 0 0 0 6.4 0l3.2-3.2a4.5 4.5 0 0 0-6.4-6.4L12 5.6M14 10a4.5 4.5 0 0 0-6.4 0l-3.2 3.2a4.5 4.5 0 0 0 6.4 6.4L12 18.4",
  info: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM12 7v.25M10.5 11H12v6m-1.5 0h3",
  overdue: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM12 7v6m0 4v-.25",
  upcoming: "M10.3 4a2 2 0 0 1 3.4 0l8.1 14a2 2 0 0 1-1.7 3H3.9a2 2 0 0 1-1.7-3ZM12 9v4m0 4v-.25",
  check: "M5 12.5l4.5 4.5L19 7.5",
  clock: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM12 7v5l4 2",
  reschedule: "M21 12a9 9 0 1 1-2.6-6.4L21 8m0-5v5h-5M12 7v5l3 2",
  undo: "M4 11h10a5 5 0 0 1 0 10h-3M9 6l-5 5 5 5",
  list: "M9 6h12M9 12h12M9 18h12M4 6v.25M4 12v.25M4 18v.25",
  note: "M5 3h14v13l-5 5H5ZM14 21v-5h5",
  folderIn: "M2 6q0-2 2-2h6l3 3h7q2 0 2 2v9q0 2-2 2H4q-2 0-2-2ZM12 10v6.5m-3-3 3 3 3-3",
  bookmark: "M6 3h12v18l-6-4-6 4Z",
  question:
    "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM9.5 9a2.5 2.5 0 1 1 3.5 2.3q-1 .5-1 1.7m0 3.75v.25",
  swap: "M4 8h16m-4-4 4 4-4 4M20 16H4m4-4-4 4 4 4",
  star: "m12 3 2.8 5.7 6.2.9-4.5 4.4 1.1 6.2-5.6-2.9-5.6 2.9 1.1-6.2L3 9.6l6.2-.9Z",
};
export function Icon({ name }: { name: keyof typeof paths }) {
  return (
    <svg
      width="22"
      height="22"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={paths[name]} />
    </svg>
  );
}
