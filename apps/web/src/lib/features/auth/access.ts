// Pages only an administrator may open: the API refuses members what they show.
const adminPages = /^\/dashboard\/(users|settings|backups|servers|projects\/new)(\/|$)/;

export function isAdminPage(path: string): boolean {
	return adminPages.test(path);
}
