export interface Project {
	id: string;
	name: string;
	description: string;
	color: string;
	network_name: string;
	// The server of its services: not chosen yet, the plane if empty.
	worker_id?: string | null;
	created_at: string;
	updated_at: string;
}

export interface CreateProjectRequest {
	name: string;
	description?: string;
	color?: string;
}

export interface UpdateProjectRequest {
	name?: string;
	description?: string;
	color?: string;
}
