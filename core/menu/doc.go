// Package menu defines Kite's port-neutral declarative menu model, standard
// item roles, icon descriptors, and portable keyboard shortcut parsing and
// formatting.
//
// Menus are value-oriented trees built from [Menu] and [Item] using
// constructors such as [New], [Named], [Action], [Submenu], [Separator], and
// [RoleItem]. No UI port or platform package is imported.
package menu
