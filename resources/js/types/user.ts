export interface User {
    id: number;
    name: string;
    email: string;
    email_verified_at: string | null;
    is_admin: boolean;
    must_change_password: boolean;
    disabled_at: string | null;
    last_active_at: string | null;
    created_at: string;
    updated_at: string;
}
