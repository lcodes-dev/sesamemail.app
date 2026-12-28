import SignupFields, { type Answers } from '@/components/public/SignupFields';
import Card from '@/components/ui/Card';
import PublicLayout from '@/layouts/PublicLayout';
import type { PublicForm } from '@/types';

interface Props {
    form: PublicForm;
    answers: Answers;
    done: boolean;
    turnstile_site_key: string;
}

export default function SignupForm({ form, answers, done, turnstile_site_key }: Props) {
    return (
        <PublicLayout title={form.settings.title}>
            <Card>
                <div className="flex flex-col gap-3">
                    <h1 className="m-0 text-2xl">{form.settings.title}</h1>
                    {form.settings.description && <p className="m-0 text-ink-muted">{form.settings.description}</p>}
                    <SignupFields form={form} answers={answers} done={done} siteKey={turnstile_site_key} />
                </div>
            </Card>
        </PublicLayout>
    );
}
