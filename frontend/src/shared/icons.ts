export const iconPaths = {
  search: ['M10.5 3.5a7 7 0 1 0 0 14 7 7 0 0 0 0-14M16 16l5 5'],
  projects: [
    'M3.5 7.5h6l2 2h9v9.2a1.8 1.8 0 0 1-1.8 1.8H5.3a1.8 1.8 0 0 1-1.8-1.8z',
    'M3.5 7.5V5.3a1.8 1.8 0 0 1 1.8-1.8h4.4l2 2h6a1.8 1.8 0 0 1 1.8 1.8v2.2',
  ],
  portfolio: ['M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z'],
  tasks: ['m4 6 2 2 3-4M12 6h8M4 13l2 2 3-4M12 13h8M4 20h5M12 20h8'],
  inbox: ['M5 5h14l2 13a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z', 'M3.5 15H8l2 2h4l2-2h4.5M12 3v8m-3-3 3 3 3-3'],
  users: [
    'M6 8a3 3 0 1 0 6 0 3 3 0 0 0-6 0M4 20v-2a4 4 0 0 1 4-4h2a4 4 0 0 1 4 4v2M17 5a3 3 0 0 1 0 6M17 14a4 4 0 0 1 4 4v2',
  ],
  plus: ['M12 5v14M5 12h14'],
  more: ['M4.5 12h.01M12 12h.01M19.5 12h.01'],
  down: ['m6 9 6 6 6-6'],
  previous: ['m15 6-6 6 6 6'],
  next: ['m9 6 6 6-6 6'],
  edit: ['m15 4 5 5M4 20l1-6L16 3a2 2 0 0 1 3 3L8 19z'],
  document: ['M14 3H5v18h14V8zM14 3v5h5M8 12h8M8 16h6'],
  download: ['M12 3v12m-4-4 4 4 4-4M4 16v5h16v-5'],
  gantt: ['M4 3v18h17M8 7h6M11 12h8M9 17h5'],
  calendar: ['M4 5h16v16H4zM4 9h16M8 3v4M16 3v4M8 13h2M14 13h2M8 17h2'],
  link: ['m9 15 6-6M8 17l-1 1a4 4 0 0 1-6-6l5-5a4 4 0 0 1 6 0M16 7l1-1a4 4 0 0 1 6 6l-5 5a4 4 0 0 1-6 0'],
  settings: ['M4 7h16M4 17h16M8 4v6M16 14v6'],
  undo: ['M4 4v6h6M4 10a8 8 0 1 1 1 8'],
  redo: ['M20 4v6h-6M20 10a8 8 0 1 0-1 8'],
  expand: ['M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5'],
  trash: ['M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14M10 11v6M14 11v6'],
  archive: ['M4 4h16v4H4zM6 8v12h12V8M10 12h4'],
  copy: ['M8 8h12v12H8zM16 8V4H4v12h4'],
  logout: ['M10 4H4v16h6M10 12h11m-4-4 4 4-4 4'],
  lock: ['M6 10h12v11H6zM8 10V7a4 4 0 0 1 8 0v3M12 14v3'],
} as const

export type IconName = keyof typeof iconPaths
export interface MenuAction {
  key: string
  label: string
  icon?: IconName
  disabled?: boolean
  danger?: boolean
  divided?: boolean
}
