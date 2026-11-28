// Only these paths are application entry points; navigation inside the app is state-based.
export function entryPage(pathname) {
 if (pathname === '/') return 'home';
 if (pathname === '/reset-password' || pathname === '/reset-password/') return 'reset';
 if (pathname === '/privacy' || pathname === '/privacy/') return 'privacy';
 return 'not-found';
}
