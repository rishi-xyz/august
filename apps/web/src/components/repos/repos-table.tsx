import type { Repo } from "@august/shared";

import { Table, Td, Th } from "@/components/ui/table";

import { RepoSetupCell } from "./repo-setup-cell";
import { RepoRunsCell } from "./repo-runs-cell";

/** Props of {@link ReposTable}. */
export interface ReposTableProps {
  repos: Repo[];
}

/** The org's connected repositories, each with whether its pushes and pull requests start runs. */
export function ReposTable({ repos }: ReposTableProps) {
  return (
    <Table caption="Repositories">
      <thead>
        <tr>
          <Th>Repository</Th>
          <Th className="hidden sm:table-cell">Default branch</Th>
          <Th>Runs</Th>
          <Th>
            <span className="sr-only">Actions</span>
          </Th>
        </tr>
      </thead>
      <tbody>
        {repos.map((repo) => (
          <tr key={repo.id}>
            <Td className="font-medium wrap-anywhere">{repo.full_name}</Td>
            <Td className="hidden font-mono text-xs sm:table-cell">{repo.default_branch}</Td>
            <Td>
              <RepoRunsCell repo={repo} />
            </Td>
            <Td className="text-right">
              <RepoSetupCell repo={repo} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  );
}
