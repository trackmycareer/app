export interface User {
  id: string;
  email: string;
  name: string;
  avatar_url: string | null;
  username?: string | null;
  bio?: string | null;
  location: string | null;
  headline: string | null;
  open_to_work: string;
  provider: string;
  is_admin: boolean;
  mfa_enabled: boolean;
  email_verified: boolean;
  email_verified_at: string | null;
  newsletter_opt_in: boolean;
  newsletter_opt_in_at: string | null;
  is_one_time_supporter: boolean;
  is_subscriber: boolean;
  supporter_since: string | null;
  terms_accepted_at?: string | null;
  terms_version?: string | null;
  /** IANA zone such as "Europe/London". Null until the browser has reported one. */
  timezone?: string | null;
  created_at: string;
  updated_at: string;
}

/** Public instance config from GET /config. */
export interface AppConfig {
  polar_enabled: boolean;
  /** False when the instance has no SMTP server, so nothing can be emailed. */
  email_enabled: boolean;
}

export interface AdminActivityCounts {
  wins: number;
  jobs: number;
  certifications: number;
  certifications_passed: number;
  skills: number;
  evidence: number;
  badges: number;
}

export interface AdminGamificationSummary {
  total_points: number;
  level: number;
  level_title: string;
  current_streak: number;
  longest_streak: number;
  last_active_on: string | null;
}

export interface AdminRecentWin {
  id: string;
  title: string;
  category: string;
  occurred_on: string;
}

export interface AdminRecentJob {
  id: string;
  company: string;
  title: string;
  start_date: string;
  end_date: string | null;
}

export interface AdminRecentCert {
  id: string;
  name: string;
  provider: string;
  status: string;
  earned_date: string | null;
}

export interface AdminRecentSkill {
  id: string;
  name: string;
  category: string | null;
  proficiency: number;
}

export interface AdminCustomDomain {
  domain: string;
  status: string;
  ssl_status: string;
}

export interface AdminUserDetail {
  user: User;
  counts: AdminActivityCounts;
  gamification: AdminGamificationSummary;
  linked_accounts: PublicLinkedAccount[];
  custom_domain?: AdminCustomDomain | null;
  recent: {
    wins: AdminRecentWin[];
    jobs: AdminRecentJob[];
    certifications: AdminRecentCert[];
    skills: AdminRecentSkill[];
  };
}

export interface AuthProvidersResponse {
  providers: string[];
  registration_enabled: boolean;
}

export interface Win {
  id: string;
  user_id: string;
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: Tag[];
  job_id: string | null;
  job: WinJob | null;
  // Saving fields are only set on cost_saving wins. Amounts are integer minor units.
  saving_minor: number | null;
  saving_currency: string | null;
  saving_period: SavingPeriod | null;
  created_at: string;
  updated_at: string;
}

export type SavingPeriod = "one_off" | "annual";

export interface WinJob {
  id: string;
  title: string;
  company: string;
}

// Body for POST and PUT /wins. On update an absent field is left unchanged and an
// explicit null clears it.
export interface WinPayload {
  title?: string;
  description?: string;
  occurred_on?: string;
  category?: string;
  tag_ids?: string[];
  job_id?: string | null;
  saving_minor?: number | null;
  saving_currency?: string | null;
  saving_period?: SavingPeriod | null;
}

export interface Tag {
  id: string;
  name: string;
  colour: string;
}

export interface Job {
  id: string;
  user_id: string;
  company: string;
  title: string;
  start_date: string;
  end_date: string | null;
  employment_type: string;
  transition_type: string | null;
  location: string | null;
  work_mode: string;
  responsibilities: string | null;
  notes: string | null;
  sort_order: number;
  review?: JobReview;
  review_discovery_dismissed?: boolean;
  created_at: string;
  updated_at: string;
}

/** Performance review cycle for a role. Months are 1 (January) to 12. */
export interface JobReview {
  reminders: boolean;
  months: number[];
  /** Exact date overriding the month for the next review only. */
  next_date: string | null;
}

/** Body for POST and PUT /jobs. On PUT, null resets the review cycle. */
export type JobPayload = Partial<Omit<Job, "review">> & { review?: JobReview | null };

// Per user working time used to turn day, hour and week rates into yearly
// figures. hours_per_year may have one decimal place (e.g. 1462.5).
export interface WorkingTime {
  days_per_year: number;
  hours_per_year: number;
  weeks_per_year: number;
}

export type PayBasis = "annual" | "monthly" | "weekly" | "daily" | "hourly" | "one_off";

// Amounts are integers in minor units (for example pennies), matching the
// backend, so totals stay exact. Convert to/from major units at the UI edge.
export interface CompensationAmounts {
  base: number;
  bonus: number;
  equity: number;
  other: number;
  note?: string | null;
}

export interface Compensation {
  id: string;
  job_id: string;
  effective_date: string;
  currency: string;
  pay_basis: PayBasis;
  amounts: CompensationAmounts;
  created_at: string;
  updated_at: string;
}

export type ApplicationStatus =
  | "wishlist"
  | "applied"
  | "screen"
  | "interview"
  | "offer"
  | "accepted"
  | "rejected";

export interface Application {
  id: string;
  user_id: string;
  company: string;
  title: string;
  status: ApplicationStatus;
  location: string | null;
  work_mode: string | null;
  job_url: string | null;
  source: string | null;
  salary: string | null;
  applied_date: string | null;
  notes: string | null;
  sort_order: number;
  created_at: string;
  updated_at: string;
}

export interface Certification {
  id: string;
  user_id: string;
  name: string;
  provider: string;
  status: "planning" | "studying" | "scheduled" | "passed" | "expired";
  earned_date: string | null;
  expiry_date: string | null;
  cost: number | null;
  currency: string;
  credential_url: string | null;
  study_notes: string | null;
  study_progress: number;
  created_at: string;
  updated_at: string;
}

export interface Skill {
  id: string;
  user_id: string;
  name: string;
  category: string | null;
  proficiency: number;
  notes: string | null;
  evidence: SkillEvidence[];
  created_at: string;
  updated_at: string;
}

export interface SkillEvidence {
  id: string;
  skill_id: string;
  evidence_type: "win" | "certification" | "job";
  evidence_id: string;
  created_at: string;
}

export interface PaginatedResponse<T> {
  data: T[];
  total: number;
}

export interface Badge {
  id: string;
  name: string;
  description: string | null;
  icon: string;
  colour: string;
  tier: "bronze" | "silver" | "gold";
  condition_type: "count" | "streak" | "action";
  condition_config: Record<string, unknown>;
  is_default: boolean;
  earned: boolean;
  awarded_at: string | null;
  created_at: string;
}

export interface GamificationProgress {
  total_points: number;
  level: number;
  level_title: string;
  next_level: number;
  next_level_at: number;
  badges_earned: number;
  current_streak: number;
  longest_streak: number;
}

export interface HeatmapEntry {
  date: string;
  count: number;
}

export interface UserStreak {
  current_streak: number;
  longest_streak: number;
  last_active_on: string | null;
  freeze_available_this_week?: boolean;
}

export interface Award {
  type: "badge" | "level_up";
  badge?: Badge;
  level?: number;
  level_title?: string;
}

export interface ProfileVisibility {
  jobs: boolean;
  certifications: boolean;
  skills: boolean;
  wins: boolean;
  badges: boolean;
}

export interface ProfileSettings {
  name: string;
  username: string | null;
  bio: string | null;
  location: string | null;
  headline: string | null;
  open_to_work: string;
  profile_visibility: ProfileVisibility;
}

export interface PublicProfile {
  name: string;
  bio: string | null;
  location: string | null;
  headline: string | null;
  open_to_work: string;
  avatar_url: string | null;
  is_staff: boolean;
  is_supporter: boolean;
  is_custom_domain?: boolean;
  accent_colour?: string;
  linked_accounts: PublicLinkedAccount[];
  level: number;
  level_title: string;
  badges: Badge[];
  jobs?: Job[];
  certifications?: Certification[];
  skills?: Skill[];
  wins?: Win[];
}

export interface JobPreview {
  company: string;
  title: string;
  start_date: string;
  end_date?: string;
  employment_type?: string;
  location?: string;
  work_mode?: string;
  responsibilities?: string;
  notes?: string;
}

export interface CertPreview {
  name: string;
  provider: string;
  status?: string;
  earned_date?: string;
  expiry_date?: string;
  credential_url?: string;
}

export interface SkillPreview {
  name: string;
  category?: string;
  proficiency?: number;
}

export interface WinPreview {
  title: string;
  description?: string;
  occurred_on?: string;
  category?: string;
}

export interface ImportPreview {
  source: string;
  profile?: { name: string; bio: string };
  jobs: JobPreview[];
  certifications: CertPreview[];
  skills: SkillPreview[];
  wins: WinPreview[];
  warnings: string[];
}

export interface ImportResult {
  jobs_created: number;
  certifications_created: number;
  skills_created: number;
  wins_created: number;
  profile_updated: boolean;
}

export interface CompanyResult {
  name: string;
  source: "user" | "companies_house";
  company_number?: string;
  status?: string;
}

export interface JobTitleResult {
  title: string;
  source: "user" | "common";
}

export interface CertSearchResult {
  name: string;
  provider: string;
  source: "user" | "common";
}

export interface SkillSearchResult {
  name: string;
  category: string;
  source: "user" | "common";
}

export interface LinkedAccount {
  id: string;
  provider: "linkedin" | "github" | "website";
  profile_url: string;
  verified: boolean;
  verify_token?: string;
  verified_at: string | null;
  created_at: string;
}

export interface PublicLinkedAccount {
  provider: "linkedin" | "github" | "website";
  profile_url: string;
  verified: boolean;
  verified_at: string | null;
}

export interface LocationResult {
  label: string;
  source: "user" | "photon";
}

export interface MFAStatus {
  enabled: boolean;
  methods: string[];
  passkey_count: number;
  backup_codes_remaining: number;
}

export interface PasskeyInfo {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
}

export interface CustomDomain {
  id: string;
  domain: string;
  status: "pending" | "active" | "failed";
  ssl_status: string;
  accent_colour: string;
  cname_target: string;
  created_at: string;
  verified_at: string | null;
}

export type NotificationType =
  | "cert_expiry_90"
  | "cert_expiry_30"
  | "cert_expiry_7"
  | "cert_expired"
  | "review_upcoming";

export interface Notification {
  id: string;
  type: NotificationType;
  title: string;
  body: string;
  related_certification_id?: string | null;
  related_job_id?: string | null;
  /** In-app path to open. Always validated with isSafeInAppPath before use. */
  link?: string | null;
  reminder_for_date?: string | null;
  read_at?: string | null;
  created_at: string;
}

export interface NotificationListResponse {
  notifications: Notification[];
  total: number;
}

export interface NotificationPreferences {
  enabled: boolean;
  remind_90: boolean;
  remind_30: boolean;
  remind_7: boolean;
  channel_email: boolean;
  channel_in_app: boolean;
  review_lead_weeks: ReviewLeadWeeks;
}

export type ReviewLeadWeeks = 2 | 4 | 6;

// Weekly prompt to log wins. Shapes follow
// docs/superpowers/specs/2026-12-04-round1-plan-and-api-contract.md section 2.3.

/** ISO weekday, 1 = Monday. The prompt can run Monday to Friday. */
export type PromptWeekday = 1 | 2 | 3 | 4 | 5;

export type PromptSlot = "morning" | "afternoon" | "evening";

export interface WeeklyPrompt {
  enabled: boolean;
  status: "off" | "active" | "paused";
  weekday: PromptWeekday;
  slot: PromptSlot;
  /** Local "HH:MM" for the slot. */
  slot_time: string;
  timezone: string | null;
  paused_at: string | null;
  /** SMTP configured and the address verified. */
  email_available: boolean;
  next_prompt_at: string | null;
  offer_eligible: boolean;
}

export interface WeeklyPromptUpdate {
  enabled?: boolean;
  weekday?: PromptWeekday;
  slot?: PromptSlot;
  timezone?: string;
}

export interface PromptQuestion {
  text: string;
  category: string;
}

export interface WeeklyPromptWeek {
  /** Local ISO Monday, "YYYY-MM-DD". */
  week_start: string;
  logged: boolean;
}

export interface WeeklyPromptSummary {
  timezone: string | null;
  current_week_start: string;
  /** Always 8 entries, oldest first; the last is the current week. */
  weeks: WeeklyPromptWeek[];
  weeks_logged: number;
  has_any_wins: boolean;
  logged_this_week: boolean;
  card: {
    show: boolean;
    hidden_until: string | null;
    questions: PromptQuestion[];
  };
}

export type EmailAction = "turn_off" | "turn_on" | "resume" | "pause";

export interface EmailActionStatus {
  purpose: "weekly_prompt";
  weekly_prompt: {
    enabled: boolean;
    paused: boolean;
    weekday: PromptWeekday;
    slot: PromptSlot;
    slot_time: string;
    timezone: string | null;
    next_prompt_at: string | null;
  };
}

// Performance review reminders (section 2.6 of the round 1 contract).

export type ReviewPrefillBasis = "last_packet" | "previous_review" | "role_start";

export interface ReviewPrefill {
  from: string;
  basis: ReviewPrefillBasis;
  capped: boolean;
}

export interface UpcomingReview {
  job_id: string;
  job_title: string;
  company: string;
  review_date: string;
  /** True when review_date is an exact date rather than the first of a month. */
  exact: boolean;
  label: string;
  reminder_from: string;
  in_window: boolean;
  days_until: number;
  recent_packet: boolean;
  prefill: ReviewPrefill;
  packet_path: string;
}

export interface ReviewDiscovery {
  job_id: string;
  job_title: string;
  company: string;
}

export interface ReviewsUpcoming {
  lead_weeks: ReviewLeadWeeks;
  upcoming: UpcomingReview[];
  discovery: ReviewDiscovery[];
}

// Review packets. Shapes follow docs/superpowers/specs/2026-11-09-review-packet-api-contract.md.

export type PacketTemplate = "brag_doc" | "by_tag" | "chronological";

export type PeriodPreset = "current_job" | "last_quarter" | "last_6_months" | "custom";

export type PacketSourceType = "win" | "certification" | "skill";

export type CertificationStatus = Certification["status"];

export interface PacketDocumentItem {
  id: string;
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: string[];
  note: string | null;
}

export interface PacketDocumentSection {
  key: string;
  title: string;
  items: PacketDocumentItem[];
}

export interface PacketDocumentCertification {
  id: string;
  name: string;
  provider: string;
  status: CertificationStatus;
  earned_date: string | null;
}

export interface PacketDocumentSkill {
  id: string;
  name: string;
  evidence: string[];
}

export interface PacketDocument {
  title: string;
  sender_name: string;
  period_start: string;
  period_end: string;
  template: PacketTemplate;
  intro: string;
  goals: string;
  updated_on: string | null;
  highlights: PacketDocumentItem[];
  sections: PacketDocumentSection[];
  certifications: PacketDocumentCertification[];
  skills: PacketDocumentSkill[];
}

export interface PacketLinkCounts {
  active: number;
  expired: number;
  revoked: number;
}

export interface PacketDrift {
  edited: number;
  added: number;
  deleted: number;
}

export interface PacketSummary {
  id: string;
  title: string;
  period_start: string;
  period_end: string;
  period_preset: PeriodPreset;
  template: PacketTemplate;
  item_count: number;
  created_at: string;
  updated_at: string;
  content_updated_at: string | null;
  links: PacketLinkCounts;
  any_active_opened: boolean;
  drift_count: number;
  /** Owner only. Set when the packet is limited to one role that still exists. */
  role_job_id: string | null;
  /** "Title, Company" of the live role, or the snapshot taken on save once it is deleted. */
  role_label: string | null;
  /** The packet was limited to a role that has since been deleted. */
  role_deleted: boolean;
}

export interface PacketWinContent {
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: { id: string; name: string }[];
}

export interface PacketCertificationContent {
  name: string;
  provider: string;
  status: CertificationStatus;
  earned_date: string | null;
}

export interface PacketEvidenceRef {
  source_type: "win" | "certification";
  source_id: string;
}

export interface PacketSkillContent {
  name: string;
  evidence: PacketEvidenceRef[];
}

export type PacketSourceStatus = "current" | "edited" | "deleted";

interface PacketItemBase {
  source_id: string;
  included: boolean;
  highlight_rank: number | null;
  note: string | null;
  source_status: PacketSourceStatus;
}

export type PacketItem =
  | (PacketItemBase & { source_type: "win"; win: PacketWinContent })
  | (PacketItemBase & { source_type: "certification"; certification: PacketCertificationContent })
  | (PacketItemBase & { source_type: "skill"; skill: PacketSkillContent });

export interface PacketDetail extends PacketSummary {
  intro: string;
  goals: string;
  tag_section_ids: string[];
  document: PacketDocument;
  items: PacketItem[];
  drift: PacketDrift;
}

export interface PacketWriteItem {
  source_type: PacketSourceType;
  source_id: string;
  included: boolean;
  highlight_rank: number | null;
  note: string | null;
}

export interface PacketWrite {
  title: string;
  period_preset: PeriodPreset;
  period_start: string;
  period_end: string;
  template: PacketTemplate;
  tag_section_ids: string[];
  intro: string;
  goals: string;
  refresh_content: boolean;
  /** Null includes every win in the period. */
  role_job_id: string | null;
  items: PacketWriteItem[];
}

export interface PacketSourceWin {
  id: string;
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: Tag[];
}

export interface PacketSourceCertification extends PacketCertificationContent {
  id: string;
}

export interface PacketSourceSkill {
  id: string;
  name: string;
  evidence: PacketEvidenceRef[];
}

export interface PacketSource {
  wins: PacketSourceWin[];
  certifications: PacketSourceCertification[];
  skills: PacketSourceSkill[];
  counts: { wins: number; certifications: number; skills: number };
  latest_win_before: string | null;
  /** Wins in the period with no role, whatever role the source was filtered by. */
  unlinked_win_count: number;
}

export interface RoleBackfillPreview {
  /** Unlinked wins covered by exactly one role. */
  linkable: number;
  /** Unlinked wins covered by two or more roles, which are left alone. */
  ambiguous: number;
}

export interface RoleBackfillResult {
  linked: number;
  ambiguous: number;
}

export type ShareLinkStatus = "active" | "expired" | "revoked";

export type ShareLinkExpiryDays = 7 | 30 | 90;

export interface ShareLink {
  id: string;
  label: string;
  created_at: string;
  expires_at: string;
  revoked_at: string | null;
  first_opened_at: string | null;
  last_opened_at: string | null;
  open_count: number;
  status: ShareLinkStatus;
}

export interface CreatedShareLink {
  link: ShareLink;
  url: string;
}

export interface SharedPacket {
  document: PacketDocument;
  expires_at: string;
}

// Global search. The server decides what matches and which words to mark; the
// client only renders segments as text and <mark>, never HTML.
export type SearchType =
  | "win"
  | "job"
  | "certification"
  | "skill"
  | "application"
  | "packet"
  | "tag";

export interface SearchSegment {
  text: string;
  match: boolean;
}

interface SearchItemBase {
  id: string;
  title: SearchSegment[];
  snippet: SearchSegment[] | null;
  date: string | null;
}

export type SearchItem =
  | (SearchItemBase & { type: "win"; meta: { category: string; tags: Tag[] } })
  | (SearchItemBase & {
      type: "job";
      meta: { company: SearchSegment[]; start_date: string; end_date: string | null };
    })
  | (SearchItemBase & {
      type: "certification";
      meta: {
        provider: SearchSegment[];
        status: CertificationStatus;
        earned_date: string | null;
      };
    })
  | (SearchItemBase & {
      type: "skill";
      meta: { category: SearchSegment[] | null; proficiency: number };
    })
  | (SearchItemBase & {
      type: "application";
      meta: {
        company: SearchSegment[];
        status: ApplicationStatus;
        applied_date: string | null;
      };
    })
  | (SearchItemBase & {
      type: "packet";
      meta: { period_start: string; period_end: string; role_label: string | null };
    })
  | (SearchItemBase & { type: "tag"; meta: { colour: string; win_count: number } });

export interface SearchGroup {
  type: SearchType;
  total: number;
  items: SearchItem[];
}

export interface SearchPaletteResult {
  searchable: boolean;
  total: number;
  groups: SearchGroup[];
}

export interface SearchResultsPage {
  searchable: boolean;
  type: SearchType;
  counts: Record<SearchType, number> | null;
  total: number;
  items: SearchItem[];
  offset: number;
  next_offset: number | null;
}

export type SearchSort = "relevance" | "newest";

export interface SearchResultsParams {
  q: string;
  type?: SearchType;
  date_from?: string;
  date_to?: string;
  category?: string;
  tag?: string;
  sort?: SearchSort;
  offset?: number;
}
