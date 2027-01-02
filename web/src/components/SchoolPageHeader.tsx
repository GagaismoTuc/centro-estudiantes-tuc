import type { ReactNode } from "react";
import { PageTitle } from "./Page.tsx";

type SchoolPageHeaderProps = {
  eyebrow: string;
  title: string;
  description: string;
  children?: ReactNode;
};

export function SchoolPageHeader({ eyebrow, title, description, children }: SchoolPageHeaderProps) {
  return (
    <header className="page-header">
      <div>
        <PageTitle eyebrow={eyebrow}>{title}</PageTitle>
        <p className="page-header__school">{description}</p>
      </div>
      {children && <div className="page-actions">{children}</div>}
    </header>
  );
}
